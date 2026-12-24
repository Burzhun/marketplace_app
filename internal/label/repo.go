package label

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/uchaloop/pgfx"
)

type repo struct {
	db *pgfx.DB
}

func makeRepo(db *pgfx.DB) *repo {
	return &repo{db: db}
}

func (r *repo) FetchLabel(ctx context.Context, source int, postingNumber string) ([]byte, error) {
	if source == 2 {
		orderID, err := strconv.ParseInt(postingNumber, 10, 64)
		// Сохраняем точное строковое соответствие прежнего запроса.
		if err != nil || strconv.FormatInt(orderID, 10) != postingNumber {
			return nil, pgx.ErrNoRows
		}

		return r.db.FetchValue[[]byte](ctx, `
            SELECT l.file FROM wb_order.label AS l
            JOIN wb_order."order" AS o ON o.id = l.order_id
            WHERE o.order_id = $1`, orderID)
	}

	// Сначала разрешаем владельца номера, даже если PDF одного из кабинетов ещё нет.
	type match struct {
		Content []byte `db:"content"`
	}
	rows, err := r.db.FetchRows[match](ctx, `
        SELECT pdf.content
        FROM ozon_order.posting AS p
        LEFT JOIN LATERAL (
            SELECT l.content FROM ozon_order.label AS l
            WHERE l.client_id = p.client_id AND l.posting_number = p.posting_number
                AND l.platform_id = $1
            ORDER BY CASE l.type WHEN 'big_label' THEN 0 ELSE 1 END
            LIMIT 1
        ) AS pdf ON true
        WHERE $1::integer = 1 AND p.posting_number = $2
        LIMIT 2`, source, postingNumber)
	if err != nil {
		return nil, err
	}
	if len(rows) > 1 {
		return nil, ErrAmbiguous
	}
	if len(rows) == 0 || len(rows[0].Content) == 0 {
		return nil, pgx.ErrNoRows
	}
	return rows[0].Content, nil
}

func (r *repo) FetchSupplyDocumentByERP(ctx context.Context, id string) ([]byte, error) {
	const query = `
		SELECT d.file
		FROM wb_order.supply_document AS d
		INNER JOIN wb_order.supply AS s ON s.id = d.supply_id
		WHERE s.erp_supply_id = $1
	`

	return r.db.FetchValue[[]byte](ctx, query, id)
}

func (r *repo) FetchSupplyDocumentByWB(ctx context.Context, id string) ([]byte, error) {
	const query = `
		SELECT d.file
		FROM wb_order.supply_document AS d
		INNER JOIN wb_order.supply AS s ON s.id = d.supply_id
		WHERE s.wb_supply_id = $1
	`

	return r.db.FetchValue[[]byte](ctx, query, id)
}

func (r *repo) FetchOzonSupplyDocument(ctx context.Context, clientID, supplyID string, isContentIncluded bool) (OzonSupplyDocument, error) {
	rows, err := r.db.FetchRows[OzonSupplyDocument](ctx, `
        WITH matched AS (
            SELECT DISTINCT c.id
            FROM ozon_order.supply_posting sp
            JOIN ozon_order.posting p ON p.client_id=sp.client_id AND p.posting_number=sp.posting_number
            LEFT JOIN ozon_order.carriage_posting cp ON cp.order_id=p.id AND cp.supply_id=sp.supply_id
            LEFT JOIN ozon_order.carriage c ON c.id=cp.carriage_id AND c.client_id=sp.client_id
            WHERE sp.client_id=$1 AND sp.supply_id=$2
        )
        SELECT COALESCE(c.carriage_id,0) AS carriage_id,
            COALESCE(c.state,'waiting_allocation') AS state,
            d.carriage_id IS NOT NULL AS ready,
            COALESCE(c.containers_count,0) AS containers_count,
            COALESCE((SELECT array_agg(p2.posting_number ORDER BY p2.posting_number)
                FROM ozon_order.carriage_posting cp2 JOIN ozon_order.posting p2 ON p2.id=cp2.order_id
                WHERE cp2.carriage_id=c.id),ARRAY[]::text[]) AS posting_numbers,
            CASE WHEN $3 THEN d.content ELSE NULL END AS content
        FROM matched m
        LEFT JOIN ozon_order.carriage c ON c.id=m.id
        LEFT JOIN ozon_order.carriage_document d ON d.carriage_id=c.id
        `, clientID, supplyID, isContentIncluded)
	if err != nil {
		return OzonSupplyDocument{}, err
	}
	if len(rows) == 0 {
		return OzonSupplyDocument{}, pgx.ErrNoRows
	}
	if len(rows) != 1 {
		return OzonSupplyDocument{}, errors.New("ERP supply has multiple Ozon carriages")
	}

	return rows[0], nil
}
