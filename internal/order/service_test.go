package order

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

type statsRepository struct {
	Repository
	stats         []OrderStat
	daily         []DailyOrderStat
	statsErr      error
	dailyErr      error
	dailyCalls    int
	productsCount int64
	productsErr   error
}

func (r *statsRepository) GetOrderStats(context.Context) ([]OrderStat, error) {
	return r.stats, r.statsErr
}

func (r *statsRepository) GetDailyOrderStats(context.Context) ([]DailyOrderStat, error) {
	r.dailyCalls++
	return r.daily, r.dailyErr
}

func (r *statsRepository) GetProductsCount(context.Context) (int64, error) {
	return r.productsCount, r.productsErr
}

func TestGetOrderStats(t *testing.T) {
	failure := errors.New("database unavailable")
	stats := []OrderStat{{
		Status: pgtype.Text{String: "delivered", Valid: true},
		Sum:    pgtype.Float8{Float64: 125.5, Valid: true},
	}}
	daily := []DailyOrderStat{{Date: "2026-12-11", OrdersCount: 5, DeliveredCount: 2}}

	for _, tc := range []struct {
		name       string
		repo       statsRepository
		want       OrderStats
		wantErr    error
		dailyCalls int
	}{
		{
			name:       "preserves sums and adds daily and product counts",
			repo:       statsRepository{stats: stats, daily: daily, productsCount: 7},
			want:       OrderStats{Data: stats, Daily: daily, ProductsCount: 7},
			dailyCalls: 1,
		},
		{
			name:       "empty results are arrays",
			want:       OrderStats{Data: []OrderStat{}, Daily: []DailyOrderStat{}},
			dailyCalls: 1,
		},
		{
			name:    "sum failure stops processing",
			repo:    statsRepository{statsErr: failure},
			wantErr: failure,
		},
		{
			name:       "daily failure does not return partial statistics",
			repo:       statsRepository{stats: stats, dailyErr: failure},
			wantErr:    failure,
			dailyCalls: 1,
		},
		{
			name:       "product count failure does not return partial statistics",
			repo:       statsRepository{stats: stats, daily: daily, productsErr: failure},
			wantErr:    failure,
			dailyCalls: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := makeService(&tc.repo).GetOrderStats(t.Context())
			if !errors.Is(err, tc.wantErr) || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("GetOrderStats() = %+v, %v; want %+v, %v", got, err, tc.want, tc.wantErr)
			}
			if tc.repo.dailyCalls != tc.dailyCalls {
				t.Fatalf("daily calls = %d, want %d", tc.repo.dailyCalls, tc.dailyCalls)
			}
		})
	}
}
