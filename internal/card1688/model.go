package card1688

import (
	"encoding/json"

	"github.com/jackc/pgx/v5/pgtype"
)

type StoreData struct {
	SellerName pgtype.Text    `db:"seller_name" json:"seller_name"`
	Platform   pgtype.Text    `db:"platform" json:"platform"`
	Price      pgtype.Numeric `db:"price" json:"price"`
	Amount     pgtype.Int4    `db:"amount" json:"amount"`
}

type Card struct {
	ID                pgtype.Text     `db:"id" json:"id"`
	OfferID           int64           `db:"offer_id" json:"offer_id"`
	SKUID             pgtype.Int8     `db:"sku_id" json:"sku_id"`
	Title             string          `db:"title" json:"title"`
	CategoryID        pgtype.Int8     `db:"category_id" json:"category_id"`
	Price             pgtype.Numeric  `db:"price" json:"price"`
	Image             pgtype.Text     `db:"image" json:"image"`
	DescriptionImages []string        `db:"description_images" json:"description_images"`
	Length            pgtype.Numeric  `db:"length" json:"length"`
	Width             pgtype.Numeric  `db:"width" json:"width"`
	Height            pgtype.Numeric  `db:"height" json:"height"`
	DimensionUnit     string          `db:"-" json:"dimension_unit"`
	Weight            pgtype.Numeric  `db:"weight" json:"weight"`
	WeightUnit        string          `db:"-" json:"weight_unit"`
	Attributes        json.RawMessage `db:"attributes" json:"attributes"`
	OzonPrice         pgtype.Numeric  `db:"ozon_price" json:"ozon_price"`
	WBPrice           pgtype.Numeric  `db:"wb_price" json:"wb_price"`
	Category          string          `db:"category" json:"category"`
	OrdersCount       pgtype.Int8     `db:"orders_count" json:"orders_count"`
	OrdersSum         pgtype.Numeric  `db:"orders_sum" json:"orders_sum"`
	OzonMarkup        pgtype.Numeric  `db:"ozon_markup" json:"ozon_markup"`
	WBMarkup          pgtype.Numeric  `db:"wb_markup" json:"wb_markup"`
	SellersCount      pgtype.Int8     `db:"sellers_count" json:"sellers_count"`

	StoresData []StoreData `db:"-" json:"stores"`
}

type Cards struct {
	Data []Card `json:"data"`
}
