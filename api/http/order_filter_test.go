package http

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	v1 "efiro-api/api/http/v1"
	"efiro-api/internal/order"

	"github.com/uchaloop/secret/v2"
)

type orderFilterService struct {
	filter order.Filter
	page   int
}

func (s *orderFilterService) GetAll(_ context.Context, page int, filter order.Filter) (order.Orders, error) {
	s.page, s.filter = page, filter
	return order.Orders{Data: []order.Order{}}, nil
}

func (s *orderFilterService) GetOrderStats(context.Context) (order.OrderStats, error) {
	return order.OrderStats{}, nil
}

func TestOrdersMarketplaceFilter(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  string
		valid bool
	}{
		{"", "", true}, {"&type=", "", true}, {"&type=OZON", "", false},
		{"&type=OZ", "OZ", true}, {"&type=WB", "WB", true}, {"&type=invalid", "", false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			service := &orderFilterService{}
			router, err := makeTestRouter(handlers{Order: v1.MakeOrderHandler(service)}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
			if err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, authenticatedGET("/v1/orders?page=2&id=9223372036854775806&status=delivered&date_from=2026-12-01&date_to=2026-12-17"+tc.query))
			if !tc.valid {
				if recorder.Code != http.StatusBadRequest || service.page != 0 {
					t.Fatalf("status=%d page=%d body=%s", recorder.Code, service.page, recorder.Body.String())
				}
				return
			}
			want := order.Filter{
				Id:       9223372036854775806,
				Type:     tc.want,
				Status:   "delivered",
				DateFrom: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				DateTo:   time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC),
			}
			if recorder.Code != http.StatusOK || service.page != 2 || service.filter != want {
				t.Fatalf("status=%d page=%d filter=%+v body=%s", recorder.Code, service.page, service.filter, recorder.Body.String())
			}
		})
	}
}

func TestOrdersIDValidation(t *testing.T) {
	for _, tc := range []struct {
		id     string
		wantID uint64
		valid  bool
	}{
		{"", 0, true}, {"0", 0, true}, {"000123", 123, true}, {"123", 123, true},
		{"9223372036854775807", 9223372036854775807, true},
		{"abc", 0, false}, {"12x", 0, false}, {"+12", 0, false}, {"-12", 0, false},
		{"12.3", 0, false}, {"1e3", 0, false}, {"12 3", 0, false}, {" 123", 0, false},
		{"１２", 0, false}, {"١٢", 0, false}, {"9223372036854775808", 0, false},
	} {
		t.Run(tc.id, func(t *testing.T) {
			service := &orderFilterService{}
			router, err := makeTestRouter(handlers{Order: v1.MakeOrderHandler(service)}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
			if err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, authenticatedGET("/v1/orders?id="+url.QueryEscape(tc.id)))
			if !tc.valid {
				if recorder.Code != http.StatusBadRequest || service.page != 0 {
					t.Fatalf("status=%d page=%d body=%s", recorder.Code, service.page, recorder.Body.String())
				}
				if !strings.Contains(recorder.Body.String(), "id") && !strings.Contains(recorder.Body.String(), "ID") {
					t.Fatalf("missing ID validation message: %s", recorder.Body.String())
				}
				return
			}
			if recorder.Code != http.StatusOK || service.page != 1 || service.filter.Id != tc.wantID {
				t.Fatalf("status=%d page=%d filter=%+v body=%s", recorder.Code, service.page, service.filter, recorder.Body.String())
			}
		})
	}
}

func TestOrdersStatusFilter(t *testing.T) {
	for _, status := range []string{
		"", "cancelled", "delivering", "delivered", "awaiting_deliver", "no_status",
		"invalid", "DELIVERED", " delivered", "delivered ",
	} {
		t.Run(status, func(t *testing.T) {
			service := &orderFilterService{}
			router, err := makeTestRouter(handlers{Order: v1.MakeOrderHandler(service)}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
			if err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, authenticatedGET("/v1/orders?status="+url.QueryEscape(status)))
			valid := status == "" || status == "cancelled" || status == "delivering" || status == "delivered" || status == "awaiting_deliver" || status == "no_status"
			if !valid {
				if recorder.Code != http.StatusBadRequest || service.page != 0 {
					t.Fatalf("status=%d page=%d body=%s", recorder.Code, service.page, recorder.Body.String())
				}
				return
			}
			if recorder.Code != http.StatusOK || service.page != 1 || service.filter.Status != status {
				t.Fatalf("status=%d page=%d filter=%+v body=%s", recorder.Code, service.page, service.filter, recorder.Body.String())
			}
		})
	}
}

func TestOrdersDateFilters(t *testing.T) {
	from := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		query string
		want  order.Filter
		valid bool
	}{
		{name: "missing dates", valid: true},
		{name: "empty dates", query: "date_from=&date_to=", valid: true},
		{name: "only from", query: "date_from=2026-12-10", want: order.Filter{DateFrom: from}, valid: true},
		{name: "only to", query: "date_to=2026-12-11", want: order.Filter{DateTo: to}, valid: true},
		{name: "both dates", query: "date_from=2026-12-10&date_to=2026-12-11", want: order.Filter{DateFrom: from, DateTo: to}, valid: true},
		{name: "equal dates", query: "date_from=2026-12-10&date_to=2026-12-10", want: order.Filter{DateFrom: from, DateTo: from}, valid: true},
		{name: "reversed dates", query: "date_from=2026-12-11&date_to=2026-12-10"},
		{name: "invalid lower date", query: "date_from=2026-02-30"},
		{name: "invalid upper date", query: "date_to=2026-02-30"},
		{name: "invalid format", query: "date_from=2026-2-10"},
		{name: "date with time", query: "date_to=2026-12-11T00:00:00Z"},
		{name: "year zero from", query: "date_from=0000-01-01"},
		{name: "year zero to", query: "date_to=0000-01-01"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &orderFilterService{}
			router, err := makeTestRouter(handlers{Order: v1.MakeOrderHandler(service)}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
			if err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, authenticatedGET("/v1/orders?"+tc.query))
			if !tc.valid {
				if recorder.Code != http.StatusBadRequest || service.page != 0 {
					t.Fatalf("status=%d page=%d body=%s", recorder.Code, service.page, recorder.Body.String())
				}
				return
			}
			if recorder.Code != http.StatusOK || service.page != 1 || service.filter != tc.want {
				t.Fatalf("status=%d page=%d filter=%+v want=%+v body=%s", recorder.Code, service.page, service.filter, tc.want, recorder.Body.String())
			}
		})
	}
}
