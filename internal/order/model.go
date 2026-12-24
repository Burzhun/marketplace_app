package order

import (
	"github.com/jackc/pgx/v5/pgtype"
)

type Order struct {
	OrderId      pgtype.Uint64    `db:"order_id" json:"order_id"`
	Name         pgtype.Text      `db:"name" json:"name"`
	Price        pgtype.Float4    `db:"price" json:"price"`
	Status       pgtype.Text      `db:"status" json:"status"`
	Date         pgtype.Timestamp `db:"date" json:"date"`
	Type         pgtype.Text      `db:"type" json:"type"`
	SellerName   pgtype.Text      `db:"seller_name" json:"seller_name"`
	Image        pgtype.Text      `db:"image" json:"image"`
}

type Orders struct {
	Data []Order `json:"data"`
}

type OrderStat struct {
	Status   pgtype.Text   `db:"status" json:"status"`
	Sum      pgtype.Float8 `db:"sum" json:"sum"`
	Count    pgtype.Int4   `db:"count" json:"count"`
}

type OrderStats struct {
	Data          []OrderStat      `json:"data"`
	Daily         []DailyOrderStat `json:"daily"`
	ProductsCount int64            `json:"products_count"`
}

type DailyOrderStat struct {
	Date           string `db:"date" json:"date"`
	OrdersCount    int64  `db:"orders_count" json:"orders_count"`
	DeliveredCount int64  `db:"delivered_count" json:"delivered_count"`
}
