package ozoncard

import (
	"context"

	"github.com/shopspring/decimal"
	"github.com/uchaloop/pgfx"
)

type repo struct {
	db *pgfx.DB
}

func makeRepo(db *pgfx.DB) *repo {
	return &repo{db: db}
}

func (r *repo) EnqueuePrice(ctx context.Context, offerID string, cost decimal.Decimal) (string, error) {
	const query = `
		WITH queued AS (
		    INSERT INTO ozon_card.price_queue (offer_id, cost)
		    SELECT offer_id, $2::numeric
		    FROM ozon_card.card
		    WHERE offer_id = $1
		    ON CONFLICT (offer_id) DO UPDATE
		    SET cost = EXCLUDED.cost,
		        created_at = now(),
		        attempt = 0,
		        locked_at = now()
		    WHERE price_queue.locked_at <= now()
		    RETURNING offer_id
		)
		SELECT CASE
		    WHEN EXISTS (SELECT 1 FROM queued) THEN 'queued'
		    WHEN EXISTS (SELECT 1 FROM ozon_card.card WHERE offer_id = $1) THEN 'busy'
		    ELSE 'missing'
		END
	`

	return r.db.FetchValue[string](ctx, query, offerID, cost)
}
