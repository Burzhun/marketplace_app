package v1

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"efiro-api/internal/session"

	"github.com/uchaloop/echox"
)

const testLoginToken = "test-login-token-0123456789abcdef0123456789"

func TestLogin(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		body   string
		status int
	}{
		{"valid", `{"login":"kaimen","password":"LKJ$0)_u0e9r"}`, 200},
		{"wrong password", `{"login":"kaimen","password":"wrong"}`, 401},
		{"wrong login", `{"login":"other","password":"LKJ$0)_u0e9r"}`, 401},
		{"missing", `{}`, 401},
		{"invalid JSON", `{`, 400},
		{"unknown field", `{"login":"kaimen","password":"LKJ$0)_u0e9r","role":"admin"}`, 400},
		{"trailing object", `{"login":"kaimen","password":"LKJ$0)_u0e9r"}{}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			router, err := echox.Make(echox.Config{Logger: slog.New(slog.DiscardHandler)})
			if err != nil {
				t.Fatal(err)
			}
			router.POST("/v1/login", MakeLoginHandler([]string{testLoginToken, "second-login-token"}).Login)
			request := httptest.NewRequest(http.MethodPost, "/v1/login", strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("login response must not be cached")
			}
			if tc.status == 200 {
				var body LoginResponse
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if !session.Valid(body.Token, []string{testLoginToken}, time.Now()) {
					t.Fatal("login did not issue a valid signed session")
				}
				if body.ExpiresAt < time.Now().Add(session.Lifetime-time.Minute).Unix() || body.ExpiresAt > time.Now().Add(session.Lifetime).Unix() {
					t.Fatal("login expiry must be seven days from issuance")
				}
			} else if strings.Contains(response.Body.String(), testLoginToken) {
				t.Fatal("failed login leaked the token")
			}
		})
	}
}

func TestLoginRequiresConfiguredTokens(t *testing.T) {
	router, err := echox.Make(echox.Config{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	router.POST("/v1/login", MakeLoginHandler(nil).Login)
	request := httptest.NewRequest(http.MethodPost, "/v1/login", strings.NewReader(`{"login":"kaimen","password":"LKJ$0)_u0e9r"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d", response.Code)
	}
}
