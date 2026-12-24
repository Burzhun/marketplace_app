package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	v1 "efiro-api/api/http/v1"
	"efiro-api/internal/store"

	"github.com/uchaloop/secret/v2"
)

type storeTestService struct {
	err   error
	calls int
}

func (s *storeTestService) GetAll(context.Context) (store.Stores, error) {
	s.calls++
	return store.Stores{Data: []store.Store{}}, s.err
}

func TestStoresEndpoint(t *testing.T) {
	for _, tc := range []struct {
		name       string
		authorized bool
		err        error
		status     int
	}{
		{name: "requires login", status: http.StatusUnauthorized},
		{name: "empty stores", authorized: true, status: http.StatusOK},
		{name: "database failure", authorized: true, err: errors.New("database unavailable"), status: http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &storeTestService{err: tc.err}
			router, err := makeTestRouter(handlers{Store: v1.MakeStoreHandler(service)}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodGet, "/v1/stores", nil)
			if tc.authorized {
				request = authenticatedGET("/v1/stores")
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			if recorder.Code != tc.status {
				t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
			}
			if !tc.authorized && service.calls != 0 {
				t.Fatal("unauthorized request reached store service")
			}
			if tc.status == http.StatusOK && strings.TrimSpace(recorder.Body.String()) != `{"data":[]}` {
				t.Fatalf("body=%s", recorder.Body.String())
			}
		})
	}
}
