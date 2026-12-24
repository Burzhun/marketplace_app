package order

import (
	"context"
	"time"
)

type Filter struct {
	Id       uint64
	Type     string
	Status   string
	DateFrom time.Time
	DateTo   time.Time
}

type Repository interface {
	GetOrders(ctx context.Context, page int, filter Filter) ([]Order, error)
	GetOrderStats(ctx context.Context) ([]OrderStat, error)
	GetDailyOrderStats(ctx context.Context) ([]DailyOrderStat, error)
	GetProductsCount(ctx context.Context) (int64, error)
}

type Service struct {
	repo Repository
}

func makeService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetOrders(ctx context.Context, page int, filter Filter) ([]Order, error) {
	return s.repo.GetOrders(ctx, page, filter)
}

func (s *Service) GetAll(ctx context.Context, page int, filter Filter) (Orders, error) {
	orders, err := s.GetOrders(ctx, page, filter)
	if err != nil {
		return Orders{}, err
	}
	if orders == nil {
		orders = []Order{}
	}

	return Orders{Data: orders}, nil
}

func (s *Service) GetOrderStats(ctx context.Context) (OrderStats, error) {
	stats, err := s.repo.GetOrderStats(ctx)
	if err != nil {
		return OrderStats{}, err
	}
	if stats == nil {
		stats = []OrderStat{}
	}

	daily, err := s.repo.GetDailyOrderStats(ctx)
	if err != nil {
		return OrderStats{}, err
	}
	if daily == nil {
		daily = []DailyOrderStat{}
	}

	productsCount, err := s.repo.GetProductsCount(ctx)
	if err != nil {
		return OrderStats{}, err
	}

	return OrderStats{Data: stats, Daily: daily, ProductsCount: productsCount}, nil
}
