package card1688

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

const MaxOfferIDs = 100

var ErrInvalidOfferIDs = errors.New("expected between 1 and 100 positive offer IDs")
var ErrInvalidCardID = errors.New("expected a non-empty card ID")
var ErrCardNotFound = errors.New("card not found")

type Repository interface {
	FetchCards(context.Context, []int64, *int64) ([]Card, error)
	FetchAllCards(context.Context, int) ([]Card, error)
	FetchCardByID(context.Context, string) (Card, error)
}

type Service struct {
	repo Repository
}

func makeService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Get(ctx context.Context, offerIDs []int64, skuID *int64) (Cards, error) {
	if len(offerIDs) == 0 || len(offerIDs) > MaxOfferIDs {
		return Cards{}, ErrInvalidOfferIDs
	}

	for _, id := range offerIDs {
		if id <= 0 {
			return Cards{}, ErrInvalidOfferIDs
		}
	}

	cards, err := s.repo.FetchCards(ctx, offerIDs, skuID)
	if err != nil {
		return Cards{}, err
	}

	if cards == nil {
		cards = []Card{}
	}

	for i := range cards {
		cards[i].DimensionUnit = "mm"
		cards[i].WeightUnit = "g"
	}

	return Cards{Data: cards}, nil
}

func (s *Service) GetAll(ctx context.Context, page int) (Cards, error) {
	cards, err := s.repo.FetchAllCards(ctx, page)
	if err != nil {
		return Cards{}, err
	}

	if cards == nil {
		return Cards{}, nil
	}

	for i := range cards {
		cards[i].DimensionUnit = "mm"
		cards[i].WeightUnit = "g"
	}

	return Cards{Data: cards}, nil
}

func (s *Service) GetByID(ctx context.Context, id string) (Card, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Card{}, ErrInvalidCardID
	}

	card, err := s.repo.FetchCardByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Card{}, ErrCardNotFound
	}
	if err != nil {
		return Card{}, err
	}
	card.DimensionUnit = "mm"
	card.WeightUnit = "g"
	return card, nil
}
