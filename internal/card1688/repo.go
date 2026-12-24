package card1688

import (
	"context"
	"strconv"

	"github.com/uchaloop/pgfx"
)

type repo struct {
	db       *pgfx.DB
	pageSize int
}

func makeRepo(db *pgfx.DB) *repo {
	return &repo{db: db, pageSize: 50}
}

func (r *repo) FetchCards(ctx context.Context, offerIDs []int64, skuID *int64) ([]Card, error) {
	const query = `
		SELECT
		    id,
		    offer_id,
		    sku_id,
		    title,
		    category_id,
		    price,
		    image,
		    description_images,
		    length,
		    width,
		    height,
		    weight,
		    attributes
		FROM "1688".card
		WHERE offer_id = ANY($1::bigint[]) AND
		    ($2::bigint IS NULL OR
		        sku_id = $2)
		ORDER BY offer_id, sku_id NULLS FIRST
	`

	return r.db.FetchRows[Card](ctx, query, offerIDs, skuID)
}

func (r *repo) FetchAllCards(ctx context.Context, pageNumber int) ([]Card, error) {
	offset := r.pageSize * (pageNumber - 1)
	const query = translatedCardsQuery + `
		ORDER BY card1688.offer_id, card1688.sku_id NULLS FIRST
		LIMIT $1 OFFSET $2
	`

	return r.db.FetchRows[Card](ctx, query, r.pageSize, offset)
}

func (r *repo) FetchCardByID(ctx context.Context, id string) (Card, error) {
	const query = translatedCardsQuery + `
		WHERE card1688.id::text = $1
	`

	card, err := r.db.FetchRow[Card](ctx, query, id)
	if err != nil {
		return Card{}, err
	}

	vendorCode := strconv.FormatInt(card.OfferID, 10)
	if card.SKUID.Valid {
		vendorCode += "-" + strconv.FormatInt(card.SKUID.Int64, 10)
	}
	storesData, err := r.GetStoresData(ctx, vendorCode)
	if err != nil {
		return Card{}, err
	}
	card.StoresData = storesData
	return card, nil
}


const translatedCardsQuery = `
		SELECT
		    card1688.id,
		    card1688.offer_id,
		    card1688.sku_id,
		    COALESCE(tc.title, card1688.title) as title,
		    card1688.category_id,
				COALESCE(category_map.name, '') as category,
		    card1688.price,
		    card1688.image,
		    card1688.description_images,
		    card1688.length,
		    card1688.width,
		    card1688.height,
		    card1688.weight,
		    card1688.attributes,
			ozon_price_db.price as ozon_price,
			wb_price.price as wb_price,
			ozon_price_db.markup as ozon_markup,
			wb_price.markup as wb_markup,
			wb_nom.total_count as sellers_count,
			COALESCE(ozon_orders.order_count, 0)+COALESCE(wb_orders.order_count, 0) as orders_count,
			COALESCE(ozon_orders_sum.order_sum,0)+COALESCE(wb_orders_sum.order_sum,0) as orders_sum
		FROM "1688".card as card1688
		LEFT JOIN "1688".translated_card tc on tc.offer_id=card1688.offer_id and tc.sku_id=card1688.sku_id
		LEFT JOIN "1688".category_map as category_map on category_map.leaf_category_id=card1688.category_id
		LEFT JOIN "ozon_card".product as ozon_product on ozon_product.offer_id=CONCAT_WS('-', card1688.offer_id::text,card1688.sku_id::text)
		LEFT JOIN "ozon_card".price as ozon_price_db on ozon_price_db.product_id=ozon_product.product_id
		LEFT JOIN lateral (
		 SELECT nm_id,seller_id,COUNT(*) OVER() AS total_count
		    FROM "wb_card".nomenclature
		    WHERE vendor_code=CONCAT_WS('-', card1688.offer_id::text,card1688.sku_id::text)
			limit 1
		) AS wb_nom ON TRUE
		LEFT JOIN "wb_card".price as wb_price on wb_nom is not null and wb_price.nm_id=wb_nom.nm_id
		LEFT JOIN "wb_common".seller as seller on wb_nom is not null and seller.id=wb_nom.seller_id
		LEFT JOIN LATERAL (
	    SELECT COUNT(p.offer_id) AS order_count
		    FROM "ozon_order".posting_item AS p
		    WHERE p.offer_id = concat(
		        card1688.offer_id::text, '-',
		        card1688.sku_id::text
		    )
		) AS ozon_orders ON TRUE
		 LEFT JOIN LATERAL (
	    SELECT SUM(p.quantity*p.unit_price) AS order_sum
		    FROM "ozon_order".posting_item AS p
		    WHERE p.offer_id = concat(
		        card1688.offer_id::text, '-',
		        card1688.sku_id::text
		    )
		) AS ozon_orders_sum ON TRUE
		 LEFT JOIN LATERAL (
	    SELECT COUNT(o.id) AS order_count
		    FROM "wb_order".order AS o
		    WHERE o.nm_id=wb_nom.nm_id
		) AS wb_orders ON wb_nom is not null
		 LEFT JOIN LATERAL (
	    SELECT SUM(o.price) AS order_sum
		    FROM "wb_order".order AS o
		    WHERE o.nm_id=wb_nom.nm_id
		) AS wb_orders_sum ON wb_nom is not null
	`

func (r *repo) GetStoresData(ctx context.Context, vendorCode string) ([]StoreData, error) {
	const query = `SELECT wb_seller.trade_mark as seller_name, 'wb' as platform, wb_price.price as price, wb_stock.amount as amount 
			FROM wb_card.nomenclature as wb_nom
			LEFT JOIN wb_card.price wb_price on wb_price.nm_id=wb_nom.nm_id
			LEFT JOIN wb_common.seller wb_seller on wb_seller.id=wb_nom.seller_id
			LEFT JOIN wb_card.stock wb_stock on wb_stock.nm_id=wb_nom.nm_id
			where wb_nom.vendor_code=$1
			ORDER BY wb_nom.nm_id DESC LIMIT 100`

	return r.db.FetchRows[StoreData](ctx, query, vendorCode)
}
