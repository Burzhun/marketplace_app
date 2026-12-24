package http

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/uchaloop/secret/v2"
	"github.com/uchaloop/validate"
	"go.uber.org/fx"
)

const (
	readHeaderTimeout = 10 * time.Second

	// 32 символа разрешённого набора - больше 128 бит случайности.
	minBearerTokenLength = 32
)

type Config struct {
	Address string `env:"ADDRESS,notEmpty"`

	// CORSAllowOrigins — адреса браузерных клиентов через запятую.
	// Пустое значение разрешает локальные порты разработки и preview Vue.
	CORSAllowOrigins string `env:"CORS_ALLOW_ORIGINS"`

	// TokenSignatureKeys — секретные ключи подписи сеансов. Первый подписывает новые,
	// остальные позволяют проверять сеансы при ротации ключей.
	TokenSignatureKeys secret.Secret `env:"TOKEN_SIGNATURE_KEYS"`

	// TLSCertFile и TLSKeyFile - PEM-файлы сертификата и ключа. Заданы оба -
	// сервис слушает HTTPS; не заданы - обычный HTTP, как в приватном контуре.
	TLSCertFile string `env:"TLS_CERT_FILE"`
	TLSKeyFile  string `env:"TLS_KEY_FILE"`

	// RedirectAddress - необязательный HTTP-порт, который отвечает редиректом
	// на HTTPS. Пусто - порт не слушается вовсе.
	RedirectAddress string `env:"REDIRECT_ADDRESS"`

	// PriceWriteTokens — отдельные токены изменения цен через запятую.
	// Пустое значение запрещает запись цен.
	PriceWriteTokens secret.Secret `env:"PRICE_WRITE_TOKENS"`

	// MediaWriteTokens — токены записи медиа через запятую.
	// Пустое значение запрещает запись медиа.
	MediaWriteTokens secret.Secret `env:"MEDIA_WRITE_TOKENS"`
}

func (c Config) AllowedCORSOrigins() []string {

	origins := strings.Split(c.CORSAllowOrigins, ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}

	return origins
}

func (c Config) Validate() error {
	var errs validate.Errors

	errs.Require(len(c.Address) > 0, "address is required")
	errs.Require(
		(len(c.TLSCertFile) == 0) == (len(c.TLSKeyFile) == 0),
		"tls certificate and key must be set together",
	)
	errs.Require(
		len(c.RedirectAddress) == 0 || c.TLSEnabled(),
		"redirect address requires tls certificate and key",
	)

	tokens := append(c.AllowedMediaWriteTokens(), c.AllowedPriceWriteTokens()...)
	tokens = append(tokens, c.AllowedLoginTokens()...)
	for _, token := range tokens {
		if len(token) < minBearerTokenLength || !validBearerToken(token) {
			errs.Addf(
				"each bearer token must be at least %d characters of %s",
				minBearerTokenLength,
				"A-Z a-z 0-9 -._~+/=",
			)

			break
		}
	}

	return errs.Err()
}

func (c Config) AllowedLoginTokens() []string {
	tokens := c.TokenSignatureKeys.Reveal()
	if len(tokens) == 0 {
		return nil
	}

	return strings.Split(tokens, ",")
}

// AllowedPriceWriteTokens возвращает токены записи цен; пустой список запрещает запись.
func (c Config) AllowedPriceWriteTokens() []string {
	tokens := c.PriceWriteTokens.Reveal()
	if len(tokens) == 0 {
		return nil
	}

	return strings.Split(tokens, ",")
}

// AllowedMediaWriteTokens разбирает список токенов записи.
func (c Config) AllowedMediaWriteTokens() []string {
	tokens := c.MediaWriteTokens.Reveal()
	if len(tokens) == 0 {
		return nil
	}

	return strings.Split(tokens, ",")
}

// validBearerToken проверяет набор символов token68 из RFC 6750.
func validBearerToken(token string) bool {
	for _, char := range token {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9':
		case strings.ContainsRune("-._~+/=", char):
		default:
			return false
		}
	}

	return true
}

func (c Config) TLSEnabled() bool {
	return len(c.TLSCertFile) != 0
}

func makeServer(h http.Handler, cfg Config) (*http.Server, error) {
	srv := &http.Server{
		Addr:              cfg.Address,
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	if !cfg.TLSEnabled() {
		return srv, nil
	}

	// Пара читается на старте: недоступный или битый сертификат роняет
	// приложение сразу, а не на первом запросе.
	certificate, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
	if err != nil {
		return nil, fmt.Errorf("load TLS key pair: %w", err)
	}

	srv.TLSConfig = &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
	}

	return srv, nil
}

// makeRedirectServer отвечает на обычный HTTP постоянным редиректом на HTTPS:
// пришедший на http:// браузер должен увидеть переход, а не закрытый порт.
func makeRedirectServer(address string) *http.Server {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target := url.URL{
			Scheme:   "https",
			Host:     hostWithoutPort(r.Host),
			Path:     r.URL.Path,
			RawQuery: r.URL.RawQuery,
		}

		http.Redirect(w, r, target.String(), http.StatusPermanentRedirect)
	})

	return &http.Server{
		Addr:              address,
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
	}
}

func hostWithoutPort(host string) string {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		return host
	}

	return name
}

// runServer поднимает основной сервер и, если задан адрес редиректа, сервер,
// который переводит HTTP на HTTPS.
func runServer(lc fx.Lifecycle, logger *slog.Logger, srv *http.Server, cfg Config, sd fx.Shutdowner) {
	appendServer(lc, logger, sd, srv, cfg.TLSEnabled())

	if len(cfg.RedirectAddress) != 0 {
		appendServer(lc, logger, sd, makeRedirectServer(cfg.RedirectAddress), false)
	}
}

// appendServer поднимает сервер на старте приложения и гасит его на остановке.
// Упавший listener роняет процесс: молча продолжать работу без порта нельзя.
func appendServer(lc fx.Lifecycle, logger *slog.Logger, sd fx.Shutdowner, srv *http.Server, useTLS bool) {
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			listener, err := net.Listen("tcp", srv.Addr)
			if err != nil {
				return err
			}

			go func() {
				var serveErr error
				if useTLS {
					// Сертификат уже разобран в TLSConfig, файлы читать заново
					// не нужно.
					serveErr = srv.ServeTLS(listener, "", "")
				} else {
					serveErr = srv.Serve(listener)
				}

				if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
					logger.Error("http server failed", "address", srv.Addr, "error", serveErr)
					_ = sd.Shutdown(fx.ExitCode(1))
				}
			}()

			return nil
		},
		OnStop: srv.Shutdown,
	})
}
