package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/uchaloop/pgfx"
)

func TestStoresPostgreSQL(t *testing.T) {
	dsn := os.Getenv("STORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("STORE_TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(context.Background()) })
	name := fmt.Sprintf("efiro_stores_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	_, err = pool.Exec(ctx, `
		CREATE SCHEMA wb_common;
		CREATE TABLE wb_common.seller (id uuid PRIMARY KEY, name text, trade_mark text, tin text, token text);
		CREATE SCHEMA wb_card;
		CREATE TABLE wb_card.card (seller_id uuid);
		CREATE SCHEMA wb_order;
		CREATE TABLE wb_order."order" (seller_id uuid, price numeric(18,2), created_at timestamptz);
	`)
	if err != nil {
		t.Fatal(err)
	}
	service := makeService(makeRepo(&pgfx.DB{Pool: pool}))
	empty, err := service.GetAll(ctx)
	if err != nil || empty.Data == nil || len(empty.Data) != 0 {
		t.Fatalf("empty=%+v err=%v", empty, err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO wb_common.seller (id, name, trade_mark, tin, token) VALUES
			('00000000-0000-0000-0000-000000000003', NULL, NULL, NULL, 'test-private-token'),
			('00000000-0000-0000-0000-000000000002', 'Seller Alpha', 'Alpha', '1234567890', 'test-private-token'),
			('00000000-0000-0000-0000-000000000001', 'Seller Beta', 'Alpha', '001234567890', 'test-private-token');
		INSERT INTO wb_card.card (seller_id) VALUES
			('00000000-0000-0000-0000-000000000001'),
			('00000000-0000-0000-0000-000000000001'),
			('00000000-0000-0000-0000-000000000002');
		INSERT INTO wb_order."order" (seller_id, price, created_at) VALUES
			('00000000-0000-0000-0000-000000000001', 20.25, CURRENT_DATE),
			('00000000-0000-0000-0000-000000000001', 30.50, CURRENT_DATE - INTERVAL '30 days'),
			('00000000-0000-0000-0000-000000000001', 100, CURRENT_DATE - INTERVAL '30 days 1 second'),
			('00000000-0000-0000-0000-000000000002', 0, CURRENT_DATE - INTERVAL '1 day'),
			('00000000-0000-0000-0000-000000000003', 100, CURRENT_DATE - INTERVAL '31 days'),
			('00000000-0000-0000-0000-000000000099', 999, CURRENT_DATE);
	`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.GetAll(ctx)
	if err != nil || len(result.Data) != 3 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	for i, row := range response.Data {
		wantID := fmt.Sprintf("00000000-0000-0000-0000-%012d", i+1)
		if len(row) != 6 || row["id"] != wantID {
			t.Errorf("unexpected public fields or order: %v", row)
		}
	}
	for i, wantName := range []any{"Seller Beta", "Seller Alpha", nil} {
		if response.Data[i]["name"] != wantName {
			t.Errorf("store %d name=%v; want %v", i, response.Data[i]["name"], wantName)
		}
	}
	if response.Data[0]["trade_mark"] != "Alpha" || response.Data[2]["trade_mark"] != nil {
		t.Fatalf("trade marks changed: %s", raw)
	}
	if response.Data[0]["inn"] != "001234567890" || response.Data[2]["inn"] != nil {
		t.Fatalf("INN changed: %s", raw)
	}
	for i, wantCount := range []float64{2, 1, 0} {
		if response.Data[i]["card_count"] != wantCount {
			t.Errorf("store %d card_count=%v; want %v", i, response.Data[i]["card_count"], wantCount)
		}
	}
	if response.Data[0]["orders_sum"] != 50.75 || response.Data[1]["orders_sum"] != float64(0) || response.Data[2]["orders_sum"] != nil {
		t.Fatalf("orders_sum changed: %s", raw)
	}
}
