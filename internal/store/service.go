package store

import "context"

type Repository interface {
	GetStores(context.Context) ([]Store, error)
}

type Service struct {
	repo Repository
}

func makeService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetAll(ctx context.Context) (Stores, error) {
	stores, err := s.repo.GetStores(ctx)
	if err != nil {
		return Stores{}, err
	}
	if stores == nil {
		stores = []Store{}
	}
	return Stores{Data: stores}, nil
}
