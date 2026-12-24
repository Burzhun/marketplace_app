package label

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var (
	// ErrAmbiguous означает, что номер отправления есть в нескольких кабинетах.
	ErrAmbiguous = errors.New("posting number belongs to multiple accounts")
	// ErrNotFound означает, что этикетка отправления не сохранена.
	ErrNotFound = errors.New("label not found")
	// ErrSupplyDocumentNotFound означает, что поставка или её документ отсутствует.
	ErrSupplyDocumentNotFound = errors.New("supply document not found")
)

//go:generate mockgen -source=service.go -destination=./mocks/mock_repository.go -package=mocks
type Repository interface {
	FetchOzonSupplyDocument(context.Context, string, string, bool) (OzonSupplyDocument, error)
	FetchLabel(ctx context.Context, source int, postingNumber string) ([]byte, error)
	FetchSupplyDocumentByERP(ctx context.Context, id string) ([]byte, error)
	FetchSupplyDocumentByWB(ctx context.Context, id string) ([]byte, error)
}

type Service struct {
	r Repository
}

// MakeService создаёт сервис выдачи сохранённых этикеток и документов.
func MakeService(r Repository) *Service {
	return &Service{r: r}
}

// Get возвращает сохранённую этикетку отправления Ozon или задания WB либо ErrNotFound.
func (s *Service) Get(ctx context.Context, source int, postingNumber string) ([]byte, error) {
	content, err := s.r.FetchLabel(ctx, source, postingNumber)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}

	return content, err
}

// GetSupplyDocumentByERP возвращает штрихкод поставки по внешнему ID ERP.
func (s *Service) GetSupplyDocumentByERP(ctx context.Context, id string) ([]byte, error) {
	return supplyDocumentResult(s.r.FetchSupplyDocumentByERP(ctx, id))
}

// GetSupplyDocumentByWB возвращает штрихкод поставки по внешнему ID WB.
func (s *Service) GetSupplyDocumentByWB(ctx context.Context, id string) ([]byte, error) {
	return supplyDocumentResult(s.r.FetchSupplyDocumentByWB(ctx, id))
}

func supplyDocumentResult(content []byte, err error) ([]byte, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSupplyDocumentNotFound
	}

	if err != nil {
		return nil, err
	}

	return content, nil
}

// OzonSupplyDocument описывает общий документ перевозки, доступный каждой её поставке ERP.
// JSON ready и SQL ready сохранены для совместимости контракта.
type OzonSupplyDocument struct {
	CarriageID      int64    `db:"carriage_id" json:"carriageId,omitempty"`
	State           string   `db:"state" json:"state"`
	IsReady         bool     `db:"ready" json:"ready"`
	ContainersCount int      `db:"containers_count" json:"containersCount"`
	PostingNumbers  []string `db:"posting_numbers" json:"postingNumbers"`
	Scope           string   `json:"scope"`
	Content         []byte   `db:"content" json:"-"`
}

func (s *Service) GetOzonSupplyDocument(ctx context.Context, clientID, supplyID string, isContentIncluded bool) (OzonSupplyDocument, error) {
	document, err := s.r.FetchOzonSupplyDocument(ctx, clientID, supplyID, isContentIncluded)
	if errors.Is(err, pgx.ErrNoRows) {
		return OzonSupplyDocument{}, ErrSupplyDocumentNotFound
	}
	document.Scope = "carriage"

	return document, err
}
