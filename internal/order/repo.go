package order

import (
	"context"
	"fmt"
	"strings"

	"github.com/uchaloop/pgfx"
)

type repo struct {
	db       *pgfx.DB
	pageSize int
}

func makeRepo(db *pgfx.DB) *repo {
	return &repo{db: db, pageSize: 50}
}

func (r *repo) GetOrders(ctx context.Context, pageNumber int, filter Filter) ([]Order, error) {
	offset := r.pageSize * (pageNumber - 1)

	var sb strings.Builder
	sb.WriteString(`
		SELECT * FROM  (
			SELECT
				posting.order_id,
				ozon_card.name AS name,
				item.quantity*item.unit_price AS price,
				ozon_status.ozon_status AS status,
				posting.created_at AS date,
				'OZ' AS type,
				'' AS seller_name,
				tc.image AS image
				FROM ozon_order.posting AS posting
				LEFT JOIN ozon_order.posting_item AS item ON item.posting_number=posting.posting_number
				LEFT JOIN ozon_card.card AS ozon_card ON ozon_card.offer_id=item.offer_id
				LEFT JOIN ozon_order.status AS ozon_status
					ON ozon_status.client_id=posting.client_id
					AND ozon_status.posting_number=posting.posting_number
				LEFT JOIN "1688".card AS tc ON SPLIT_PART(ozon_card.offer_id, '-', 1) = tc.offer_id::text
								AND SPLIT_PART(ozon_card.offer_id, '-', 2) = COALESCE(tc.sku_id::text,'')

			UNION ALL

			SELECT orderT.order_id, wbc.title, orderT.price,
			null AS status,
			orderT.created_at AS date,
			'WB' AS type,
			seller.trade_mark AS seller_name,
			tc.image AS image
			FROM wb_order.order orderT
			LEFT JOIN wb_card.nomenclature ON nomenclature.nm_id=orderT.nm_id
			LEFT JOIN wb_card.card AS wbc ON nomenclature.vendor_code=wbc.vendor_code
			LEFT JOIN wb_common.seller seller ON seller.id=orderT.seller_id
			LEFT JOIN "1688".card AS tc ON SPLIT_PART(wbc.vendor_code, '-', 1) = tc.offer_id::text
								AND SPLIT_PART(wbc.vendor_code, '-', 2) = COALESCE(tc.sku_id::text,'')
		) AS combined
		WHERE true
`,
	)
	args := []any{offset, r.pageSize}
	if filter.Status != ""{
		if filter.Status == "no_status"{
			sb.WriteString(" AND status IS NULL")
		}else{
			args = append(args, filter.Status)
			sb.WriteString(fmt.Sprintf(" AND status = $%d", len(args)))
		}
	}
	if filter.Id!=0{
		args = append(args, filter.Id)
		sb.WriteString(fmt.Sprintf(` AND order_id = $%d`, len(args)))
	}
	if !filter.DateFrom.IsZero() {
		args = append(args, filter.DateFrom)
		sb.WriteString(fmt.Sprintf(` AND date >= $%d::date`, len(args)))
	}
	if !filter.DateTo.IsZero(){
		args = append(args, filter.DateTo)
		sb.WriteString(fmt.Sprintf(` AND date < $%d::date`, len(args)))
	}
	if filter.Type!=""{
		args = append(args, filter.Type)
		sb.WriteString(fmt.Sprintf(` AND type = $%d`, len(args)))
	}
	sb.WriteString(` ORDER BY date desc
	LIMIT $2 offset $1`)

	query := sb.String()
	

	return r.db.FetchRows[Order](ctx, query, args...)
}

func (r *repo) GetOrderStats(ctx context.Context) ([]OrderStat, error) {

	const query = `
		SELECT
				st.ozon_status AS status,
				SUM(item.quantity*item.unit_price) AS sum,
				COUNT(distinct(op.posting_number)) AS count
		FROM  ozon_order.posting as op
		LEFT JOIN ozon_order.status AS st ON op.posting_number=st.posting_number
		LEFT JOIN ozon_order.posting_item AS item ON item.posting_number=op.posting_number
		WHERE st.ozon_status IS NOT NULL
		GROUP BY  st.ozon_status
	`

	return r.db.FetchRows[OrderStat](ctx, query)
}

func (r *repo) GetDailyOrderStats(ctx context.Context) ([]DailyOrderStat, error) {
	const query = `
		WITH ozon_orders AS (
			SELECT
				min(posting.created_at)::date AS date,
				bool_and(COALESCE(status.ozon_status = 'delivered', false)) AS delivered
			FROM ozon_order.posting AS posting
			LEFT JOIN ozon_order.status AS status
				ON status.client_id = posting.client_id
				AND status.posting_number = posting.posting_number
			GROUP BY posting.client_id, posting.order_id
			HAVING min(posting.created_at) >= CURRENT_DATE - 29
				AND min(posting.created_at) < CURRENT_DATE + 1
		), orders AS (
			SELECT date, delivered FROM  ozon_orders
			UNION ALL
			SELECT
				wb.created_at::date AS date,
				COALESCE(state.status = 'COMPLETED', false) AS delivered
			FROM wb_order."order" AS wb
			LEFT JOIN wb_order.erp_state AS state ON state.order_id = wb.id
			WHERE wb.created_at >= CURRENT_DATE - 29
				AND wb.created_at < CURRENT_DATE + 1
		), counts AS (
			SELECT
				date,
				count(*) AS orders_count,
				count(*) FILTER (WHERE delivered) AS delivered_count
			FROM orders
			GROUP BY date
		)
		SELECT
			to_char(CURRENT_DATE - 29 + day, 'YYYY-MM-DD') AS date,
			COALESCE(counts.orders_count, 0) AS orders_count,
			COALESCE(counts.delivered_count, 0) AS delivered_count
		FROM generate_series(0, 29) AS days(day)
		LEFT JOIN counts ON counts.date = CURRENT_DATE - 29 + day
		ORDER BY day
	`

	return r.db.FetchRows[DailyOrderStat](ctx, query)
}

func (r *repo) GetProductsCount(ctx context.Context) (int64, error) {
	const query = `SELECT count(distinct(sku_id)) FROM  (
		SELECT  COALESCE(t.sku_id, t.offer_id) AS sku_id FROM  "1688".translated_card t
		UNION ALL
		SELECT  COALESCE(t2.sku_id, t2.offer_id) AS sku_id FROM  "1688".card t2
		UNION ALL
		SELECT  t3.sku_id FROM  "jd".card t3
		) t4`

	return r.db.FetchValue[int64](ctx, query)
}
