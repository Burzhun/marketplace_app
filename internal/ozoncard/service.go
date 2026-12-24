package ozoncard

import (
	"context"
	"errors"

	"github.com/shopspring/decimal"
)

var (
	ErrInvalidCost  = errors.New("invalid cost")
	ErrCardNotFound = errors.New("Ozon card not found")
	ErrPriceBusy    = errors.New("Ozon price update is processing")
	maxCost         = decimal.RequireFromString("9999999999999999.99")
)

type Repository interface {
	EnqueuePrice(context.Context, string, decimal.Decimal) (string, error)
}

type Service struct {
	r Repository
}

func makeService(r Repository) *Service {
	return &Service{r: r}
}

func (s *Service) QueuePrice(ctx context.Context, offerID string, cost decimal.Decimal) error {
	if len(offerID) == 0 || !cost.IsPositive() || cost.GreaterThan(maxCost) || !cost.Equal(cost.Round(2)) {
		return ErrInvalidCost
	}

	result, err := s.r.EnqueuePrice(ctx, offerID, cost)
	if err != nil {
		return err
	}

	switch result {
	case "queued":
		return nil
	case "missing":
		return ErrCardNotFound
	case "busy":
		return ErrPriceBusy
	}

	return errors.New("unexpected price queue result")
}
