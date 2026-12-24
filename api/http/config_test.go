package http

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uchaloop/secret/v2"
)

func TestConfigValidate(t *testing.T) {
	t.Parallel()
	const token = "0123456789abcdef0123456789abcdef"

	cases := map[string]struct {
		config Config
		valid  bool
	}{
		"plain http": {
			config: Config{Address: ":8080", MediaWriteTokens: secret.New(token)},
			valid:  true,
		},
		"https": {
			config: Config{
				Address:          ":8443",
				TLSCertFile:      "/app/tls/tls.crt",
				TLSKeyFile:       "/app/tls/tls.key",
				MediaWriteTokens: secret.New(token),
			},
			valid: true,
		},
		"https with redirect": {
			config: Config{
				Address:          ":8443",
				TLSCertFile:      "/app/tls/tls.crt",
				TLSKeyFile:       "/app/tls/tls.key",
				RedirectAddress:  ":8080",
				MediaWriteTokens: secret.New(token),
			},
			valid: true,
		},
		"multiple write tokens": {config: Config{Address: ":8080", MediaWriteTokens: secret.New(token + "," + token)}, valid: true},
		"no address":            {config: Config{}},
		"certificate without key": {config: Config{
			Address:          ":8443",
			TLSCertFile:      "/app/tls/tls.crt",
			MediaWriteTokens: secret.New(token),
		}},
		"key without certificate": {config: Config{
			Address:          ":8443",
			TLSKeyFile:       "/app/tls/tls.key",
			MediaWriteTokens: secret.New(token),
		}},
		"redirect without tls": {config: Config{
			Address:          ":8080",
			RedirectAddress:  ":8081",
			MediaWriteTokens: secret.New(token),
		}},
		"missing tokens disable writes": {config: Config{Address: ":8080"}, valid: true},
		"short token":                   {config: Config{Address: ":8080", MediaWriteTokens: secret.New("short")}},
		"empty token in list":           {config: Config{Address: ":8080", MediaWriteTokens: secret.New(token + ",")}},
		"invalid token character":       {config: Config{Address: ":8080", MediaWriteTokens: secret.New(token + "!")}},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := test.config.Validate()
			if test.valid && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}

			if !test.valid && err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestRedirectServerSendsToHTTPS(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/v1/media/1/650788159970/0?raw=1", nil)
	req.Host = "efiro.tech:80"
	rec := httptest.NewRecorder()

	makeRedirectServer(":8080").Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusPermanentRedirect {
		t.Fatalf("status: got %d", rec.Code)
	}

	const want = "https://efiro.tech/v1/media/1/650788159970/0?raw=1"
	if location := rec.Header().Get("Location"); location != want {
		t.Fatalf("location: got %q, want %q", location, want)
	}
}

func TestMakeServerServesTLS(t *testing.T) {
	t.Parallel()

	certFile, keyFile := writeSelfSignedPair(t)
	handler := echo.New()
	handler.GET("/api/ping", func(ctx *echo.Context) error {
		return ctx.NoContent(http.StatusOK)
	})

	server, err := makeServer(handler, Config{
		Address:     "127.0.0.1:0",
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
	})
	if err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		t.Fatal(err)
	}

	go func() {
		_ = server.ServeTLS(listener, "", "")
	}()

	t.Cleanup(func() {
		_ = server.Close()
	})

	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // самоподписанный сертификат теста
		},
	}

	response, err := client.Get("https://" + listener.Addr().String() + "/api/ping")
	if err != nil {
		t.Fatal(err)
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d", response.StatusCode)
	}

	if response.TLS == nil {
		t.Fatal("connection is not TLS")
	}
}

func TestMakeServerRejectsBrokenCertificate(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "tls.crt")
	if err := os.WriteFile(path, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := makeServer(echo.New(), Config{
		Address:     "127.0.0.1:0",
		TLSCertFile: path,
		TLSKeyFile:  path,
	}); err == nil {
		t.Fatal("expected error")
	}
}

// writeSelfSignedPair кладёт в временный каталог самоподписанную пару PEM.
func writeSelfSignedPair(t *testing.T) (string, string) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "efiro.tech"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{"efiro.tech"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	certFile := filepath.Join(dir, "tls.crt")
	keyFile := filepath.Join(dir, "tls.key")

	writePEM(t, certFile, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	writePEM(t, keyFile, &pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})

	return certFile, keyFile
}

func writePEM(t *testing.T, path string, block *pem.Block) {
	t.Helper()

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if err := pem.Encode(file, block); err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
