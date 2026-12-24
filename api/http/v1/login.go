package v1

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"efiro-api/internal/session"

	"github.com/labstack/echo/v5"
	"github.com/uchaloop/httpx/problem"
)

type LoginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

type LoginHandler struct {
	tokens []string
}

func MakeLoginHandler(tokens []string) *LoginHandler {
	return &LoginHandler{tokens: tokens}
}

func (h *LoginHandler) Login(ctx *echo.Context) error {
	ctx.Response().Header().Set("Cache-Control", "no-store")
	contentType, _, err := mime.ParseMediaType(ctx.Request().Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		return problem.MakeError(problem.Template{
			Status: http.StatusUnsupportedMediaType,
			Code:   "invalid_login_request",
			Detail: "Use application/json with login and password",
		}, nil)
	}

	var body LoginRequest
	decoder := json.NewDecoder(http.MaxBytesReader(ctx.Response(), ctx.Request().Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		return invalidLoginRequest(err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return invalidLoginRequest(err)
	}

	validLogin := subtle.ConstantTimeCompare([]byte(body.Login), []byte("kaimen"))
	validPassword := subtle.ConstantTimeCompare([]byte(body.Password), []byte("LKJ$0)_u0e9r"))
	if validLogin&validPassword != 1 {
		return problem.MakeError(problem.Template{
			Status: http.StatusUnauthorized,
			Code:   "invalid_login_credentials",
			Detail: "Invalid login or password",
		}, nil)
	}

	if len(h.tokens) == 0 {
		return problem.MakeError(problem.Template{
			Status: http.StatusServiceUnavailable,
			Code:   "login_unavailable",
			Detail: "Login tokens are not configured",
		}, nil)
	}

	token, expiresAt, err := session.Issue(h.tokens[0], time.Now())
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, LoginResponse{Token: token, ExpiresAt: expiresAt})
}

func invalidLoginRequest(err error) error {
	return problem.MakeError(problem.Template{
		Status: http.StatusBadRequest,
		Code:   "invalid_login_request",
		Detail: "Provide a JSON object with login and password",
	}, err)
}
