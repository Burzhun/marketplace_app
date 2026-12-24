package store

import (
	"context"

	"github.com/uchaloop/pgfx"
)

type repo struct {
	db *pgfx.DB
}

func makeRepo(db *pgfx.DB) *repo {
	return &repo{db: db}
}

func (r *repo) GetStores(ctx context.Context) ([]Store, error) {
	const query = `
		SELECT id, name, trade_mark, tin as inn, wb_cards.wb_card_count as card_count, wb_orders_sum.order_sum as orders_sum
		FROM wb_common.seller as seller
		left join lateral(
			select count(*) as wb_card_count from wb_card.card 
			where wb_card.card.seller_id=seller.id
		) as wb_cards on true
		
		LEFT JOIN LATERAL (
	    SELECT SUM(wb_ord.price) AS order_sum
		    FROM "wb_order".order AS wb_ord
		    WHERE wb_ord.seller_id=seller.id AND wb_ord.created_at >= CURRENT_DATE - INTERVAL '30' DAY
		) AS wb_orders_sum on true
		ORDER BY trade_mark NULLS LAST, id
	`
	return r.db.FetchRows[Store](ctx, query)
}
