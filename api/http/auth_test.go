package http

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	v1 "efiro-api/api/http/v1"
	"efiro-api/internal/session"

	"github.com/uchaloop/secret/v2"
)

const testLoginKey = "test-login-token-0123456789abcdef0123456789"

var testLoginToken = func() string {
	token, _, err := session.Issue(testLoginKey, time.Now())
	if err != nil {
		panic(err)
	}
	return token
}()

func authenticatedGET(path string) *http.Request {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("Authorization", "Bearer "+testLoginToken)
	return request
}

func TestLoginRouteCORS(t *testing.T) {
	const origin = "https://admin.example.test"
	router, err := makeTestRouter(handlers{Login: v1.MakeLoginHandler(nil)}, slog.New(slog.DiscardHandler), Config{CORSAllowOrigins: origin})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/login", strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", origin)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if response.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatal("missing login CORS header")
	}
}

func TestProtectedReadsRequireLoginToken(t *testing.T) {
	t.Parallel()
	router, err := makeTestRouter(handlers{}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"/v1/1688/card?page=1", "/v1/1688/card/123",
		"/v1/order/stats", "/v1/orders",
		"/v1/ozon/supply/erp/123/document", "/v1/ozon/supply/erp/123/document/status",
		"/v1/wb/supply/erp/123/document", "/v1/wb/supply/wb/123/document",
	} {
		for _, token := range []string{"", "wrong-token"} {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			if token != "" {
				request.Header.Set("Authorization", "Bearer "+token)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Errorf("%s status=%d", path, response.Code)
			}
			if !strings.Contains(response.Body.String(), "invalid_login_token") {
				t.Errorf("%s missing auth error code", path)
			}
		}
	}
}

func TestLoginTokenAllowsReadButRejectsPriceWrite(t *testing.T) {
	service := &card1688ContractService{}
	price := &priceServiceStub{}
	router, err := makeTestRouter(handlers{
		Card1688: v1.MakeCard1688Handler(service),
		OzonCard: v1.MakeOzonCardHandler(price),
	}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedGET("/v1/1688/card?page=1"))
	if response.Code != http.StatusOK {
		t.Fatalf("read status=%d", response.Code)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/ozon/card/123/price", strings.NewReader(`{"cost":"10.00"}`))
	request.Header.Set("Authorization", "Bearer "+testLoginToken)
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || price.called {
		t.Fatalf("write status=%d", response.Code)
	}
}

func TestLoginTokenConfiguration(t *testing.T) {
	for _, token := range []string{"short", testLoginKey + ",", testLoginKey + "!"} {
		if err := (Config{Address: ":8080", TokenSignatureKeys: secret.New(token)}).Validate(); err == nil {
			t.Errorf("accepted invalid token configuration")
		}
	}
	if err := (Config{Address: ":8080", TokenSignatureKeys: secret.New(testLoginKey)}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestExpiredLoginTokenIsRejected(t *testing.T) {
	router, err := makeTestRouter(handlers{}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
	if err != nil {
		t.Fatal(err)
	}
	expired, _, err := session.Issue(testLoginKey, time.Now().Add(-session.Lifetime))
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{expired, testLoginKey} {
		for _, target := range []struct{ method, path string }{
			{http.MethodGet, "/v1/orders"},
			{http.MethodGet, "/v1/1688/card?page=1"},
			{http.MethodDelete, "/v1/media/1/123"},
		} {
			request := httptest.NewRequest(target.method, target.path, nil)
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Errorf("%s: status=%d", target.path, response.Code)
			}
		}
	}
}
