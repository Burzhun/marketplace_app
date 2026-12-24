package ozoncard

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

type repoStub struct {
	result string
	calls  int
}

func (r *repoStub) EnqueuePrice(context.Context, string, decimal.Decimal) (string, error) {
	r.calls++
	return r.result, nil
}

func TestQueuePrice(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cost   string
		result string
		want   error
	}{
		{
			name:   "accepted",
			cost:   "79.00",
			result: "queued",
		},
		{
			name:   "leased",
			cost:   "79.00",
			result: "busy",
			want:   ErrPriceBusy,
		},
		{
			name:   "missing",
			cost:   "79.00",
			result: "missing",
			want:   ErrCardNotFound,
		},
		{
			name: "zero",
			cost: "0",
			want: ErrInvalidCost,
		},
		{
			name: "negative",
			cost: "-1",
			want: ErrInvalidCost,
		},
		{
			name: "precision",
			cost: "0.001",
			want: ErrInvalidCost,
		},
		{
			name: "overflow",
			cost: "10000000000000000",
			want: ErrInvalidCost,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &repoStub{result: tc.result}
			err := makeService(r).QueuePrice(t.Context(), "offer", decimal.RequireFromString(tc.cost))
			if !errors.Is(err, tc.want) {
				t.Fatalf("error=%v want=%v", err, tc.want)
			}
			if tc.want == ErrInvalidCost && r.calls != 0 {
				t.Fatal("invalid cost reached DB")
			}
		})
	}
}

func TestQueuePriceRejectsUnknownResult(t *testing.T) {
	for _, result := range []string{"", "unexpected"} {
		t.Run(result, func(t *testing.T) {
			r := &repoStub{result: result}
			if err := makeService(r).QueuePrice(t.Context(), "offer", decimal.NewFromInt(10)); err == nil {
				t.Fatal("unknown repository result accepted")
			}
		})
	}
}
