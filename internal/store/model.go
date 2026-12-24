package store

import "github.com/jackc/pgx/v5/pgtype"

type Store struct {
	ID            pgtype.UUID     `db:"id" json:"id"`
	Name          pgtype.Text     `db:"name" json:"name"`
	TradeMark     pgtype.Text     `db:"trade_mark" json:"trade_mark"`
	Inn           pgtype.Text     `db:"inn" json:"inn"`
	CardCount     pgtype.Int8     `db:"card_count" json:"card_count"`
	OrdersSum     pgtype.Numeric  `db:"orders_sum" json:"orders_sum"`
}

type Stores struct {
	Data []Store `json:"data"`
}
