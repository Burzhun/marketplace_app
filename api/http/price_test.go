package http

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	v1 "efiro-api/api/http/v1"
	"efiro-api/internal/ozoncard"

	"github.com/shopspring/decimal"
	"github.com/uchaloop/secret/v2"
)

type priceServiceStub struct {
	err     error
	called  bool
	offerID string
}

func (s *priceServiceStub) QueuePrice(_ context.Context, offer string, cost decimal.Decimal) error {
	s.called = true
	s.offerID = offer
	return s.err
}

func TestOzonPriceRoute(t *testing.T) {
	const token = "01234567890123456789012345678901"
	for _, tc := range []struct {
		name           string
		withoutOfferID bool
		token          string
		body           string
		failure        error
		status         int
		called         bool
	}{
		{
			name:   "no token",
			body:   `{"cost":"79.00"}`,
			status: 401,
		},
		{
			name:   "invalid token",
			token:  "wrong",
			body:   `{"cost":"79.00"}`,
			status: 401,
		},
		{
			name:   "accepted",
			token:  token,
			body:   `{"cost":"79.00"}`,
			status: 202,
			called: true,
		},
		{
			name:    "missing",
			token:   token,
			body:    `{"cost":"79.00"}`,
			failure: ozoncard.ErrCardNotFound,
			status:  404,
			called:  true,
		},
		{
			name:    "busy",
			token:   token,
			body:    `{"cost":"79.00"}`,
			failure: ozoncard.ErrPriceBusy,
			status:  409,
			called:  true,
		},
		{
			name:           "without offer ID",
			withoutOfferID: true,
			token:          token,
			body:           `{"cost":"79.00"}`,
			status:         404,
		},
		{
			name:   "invalid",
			token:  token,
			body:   `{"cost":"oops"}`,
			status: 400,
		},
		{
			name:   "unknown field",
			token:  token,
			body:   `{"cost":"79","min_price":"1"}`,
			status: 400,
		},
		{
			name:   "extra object",
			token:  token,
			body:   `{"cost":"79"}{}`,
			status: 400,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &priceServiceStub{err: tc.failure}
			router, err := makeTestRouter(
				handlers{OzonCard: v1.MakeOzonCardHandler(svc)},
				slog.New(slog.NewTextHandler(io.Discard, nil)),
				Config{PriceWriteTokens: secret.New(token)},
			)
			if err != nil {
				t.Fatal(err)
			}
			path := "/v1/ozon/card/offer-1/price"
			if tc.withoutOfferID {
				path = "/v1/ozon/card/price"
			}
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			if len(tc.token) > 0 {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tc.status || svc.called != tc.called {
				t.Fatalf("status=%d body=%s called=%v", w.Code, w.Body, svc.called)
			}
			if tc.called && svc.offerID != "offer-1" {
				t.Fatalf("offer_id=%q", svc.offerID)
			}
		})
	}
}
