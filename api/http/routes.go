package http

import (
	"crypto/subtle"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	v1 "efiro-api/api/http/v1"
	"efiro-api/docs"
	"efiro-api/internal/label"
	"efiro-api/internal/media"
	"efiro-api/internal/session"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	swaggerFiles "github.com/swaggo/files/v2"
	"github.com/uchaloop/echox"
	"github.com/uchaloop/httpx/problem"
	"go.uber.org/fx"
)

// handlers - обработчики всех версий API, их даёт модуль v1.
type handlers struct {
	fx.In

	Login    *v1.LoginHandler
	OzonCard *v1.OzonCardHandler
	Label    *v1.LabelHandler
	Card1688 *v1.Card1688Handler
	Media    *v1.MediaHandler
	Order    *v1.OrderHandler
	Store    *v1.StoreHandler
}

// makeRouter собирает echo через echox: логгер сервиса, RFC 9457 для всех
// ошибок, Recover, лог 5xx и GET /ping. Ошибки домена, которые клиент должен
// различать, описаны здесь - остальное становится безопасной 500.
func makeRouter(h handlers, logger *slog.Logger, cfg Config) (http.Handler, error) {
	cors, err := (middleware.CORSConfig{
		AllowOrigins: cfg.AllowedCORSOrigins(),
		AllowMethods: []string{
			http.MethodGet,
			http.MethodHead,
			http.MethodPost,
			http.MethodDelete,
			http.MethodOptions,
		},
		AllowHeaders:  []string{"Accept", "Authorization", "Content-Type", "If-None-Match"},
		ExposeHeaders: []string{"Retry-After", "Content-Disposition", "ETag"},
	}).ToMiddleware()
	if err != nil {
		return nil, fmt.Errorf("configure CORS: %w", err)
	}

	e, err := echox.Make(echox.Config{
		Logger:    logger,
		BodyLimit: 64 << 20,
		ProblemRules: append(
			v1.UploadProblemRules(),
			problem.WhenIs(label.ErrAmbiguous, problem.Template{
				Status: http.StatusConflict,
				Code:   "label_ambiguous",
				Detail: "Posting number belongs to multiple accounts",
			}),
			problem.WhenIs(
				label.ErrNotFound,
				problem.Template{
					Status: http.StatusNotFound,
					Code:   "label_not_found",
					Detail: "Label was not found",
				},
			),
			problem.WhenIs(
				label.ErrSupplyDocumentNotFound,
				problem.Template{
					Status: http.StatusNotFound,
					Code:   "supply_document_not_found",
					Detail: "Supply document was not found",
				},
			),
			problem.WhenIs(
				media.ErrNotFound,
				problem.Template{
					Status: http.StatusNotFound,
					Code:   "media_file_not_found",
					Detail: "Media file was not found",
				},
			),
		),
	})
	if err != nil {
		return nil, err
	}

	e.Pre(cors)
	registerRoutes(e, h, cfg)

	return e, nil
}

// registerRoutes - таблица маршрутов всего HTTP-контракта. GET /ping
// регистрирует echox.Make.
func registerRoutes(e *echo.Echo, h handlers, cfg Config) {
	e.GET("/docs", func(ctx *echo.Context) error {
		return ctx.Redirect(http.StatusTemporaryRedirect, "/docs/")
	})
	e.GET("/docs/", swaggerUI)
	e.GET("/docs/v1/openapi.yaml", openAPI)

	assets := echo.WrapHandler(http.StripPrefix("/docs/", http.FileServer(http.FS(swaggerFiles.FS))))
	e.GET("/docs/swagger-ui.css", assets)
	e.GET("/docs/swagger-ui-bundle.js", assets)

	group := e.Group("/v1")
	group.POST("/login", h.Login.Login)
	validateSession := func(token string) bool {
		return session.Valid(token, cfg.AllowedLoginTokens(), time.Now())
	}
	read := requireBearer(nil, "login", "invalid_login_token", validateSession)
	group.POST("/ozon/card/:offer_id/price", h.OzonCard.QueuePrice, requireBearer(cfg.AllowedPriceWriteTokens(), "price-write", "invalid_price_write_token"))
	group.GET("/1688/card/:offer_id", h.Card1688.GetCard, read)
	group.GET("/1688/card", h.Card1688.GetCards, read)
	group.GET("/order/stats", h.Order.GetOrderStats, read)
	group.GET("/orders", h.Order.GetAll, read)
	group.GET("/stores", h.Store.GetAll, read)
	group.GET("/label/:source/:posting_number", h.Label.Get)
	group.GET("/ozon/supply/erp/:erp_supply_id/document", h.Label.GetOzonSupplyDocument, read)
	group.GET("/ozon/supply/erp/:erp_supply_id/document/status", h.Label.GetOzonSupplyDocumentStatus, read)
	group.GET("/wb/supply/erp/:erp_supply_id/document", h.Label.GetSupplyDocumentByERP, read)
	group.GET("/wb/supply/wb/:wb_supply_id/document", h.Label.GetSupplyDocumentByWB, read)
	group.GET("/media/:origin_source/:origin_id/:position", h.Media.Get)
	group.HEAD("/media/:origin_source/:origin_id/:position", h.Media.Get)
	group.GET("/media/:origin_source/:origin_id/:position/:filename", h.Media.Get)
	group.HEAD("/media/:origin_source/:origin_id/:position/:filename", h.Media.Get)
	group.GET("/media/:origin_source/:origin_id/:position/:checksum/:filename", h.Media.Get)
	group.HEAD("/media/:origin_source/:origin_id/:position/:checksum/:filename", h.Media.Get)
	write := requireBearer(cfg.AllowedMediaWriteTokens(), "media-write", "invalid_media_write_token", validateSession)
	group.POST("/media/:origin_source/:origin_id", h.Media.Post, write)
	group.DELETE("/media/:origin_source/:origin_id", h.Media.Delete, write)
}

func requireBearer(allowedTokens []string, realm, code string, validators ...func(string) bool) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ctx *echo.Context) error {
			token := bearerToken(ctx.Request())
			valid := allowedToken(token, allowedTokens)
			for _, validate := range validators {
				if validate(token) {
					valid = true
				}
			}
			if valid {
				return next(ctx)
			}

			ctx.Response().Header().Set("WWW-Authenticate", `Bearer realm="`+realm+`"`)

			return problem.MakeError(
				problem.Template{
					Status: http.StatusUnauthorized,
					Code:   code,
					Detail: "A valid " + strings.ReplaceAll(realm, "-", " ") + " bearer token is required",
				},
				nil,
			)
		}
	}
}

// bearerToken достаёт токен из заголовка; второй заголовок Authorization
// делает запрос неприемлемым.
func bearerToken(r *http.Request) string {
	headers := r.Header.Values("Authorization")
	if len(headers) != 1 {
		return ""
	}

	scheme, token, found := strings.Cut(headers[0], " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}

	return token
}

// allowedToken сравнивает токен за постоянное время: длительность ответа не
// должна подсказывать, насколько близок подбор.
func allowedToken(token string, allowedTokens []string) bool {
	if len(token) == 0 {
		return false
	}

	matched := 0
	for _, allowed := range allowedTokens {
		matched |= subtle.ConstantTimeCompare([]byte(token), []byte(allowed))
	}

	return matched == 1
}

func openAPI(ctx *echo.Context) error {
	return ctx.Blob(http.StatusOK, "application/yaml", docs.V1OpenAPI)
}

func swaggerUI(ctx *echo.Context) error {
	return ctx.HTMLBlob(http.StatusOK, docs.SwaggerUI)
}
