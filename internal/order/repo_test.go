package order

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/uchaloop/pgfx"
)

func orderTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("ORDER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("ORDER_TEST_DATABASE_URL is not set: a local test PostgreSQL is required")
	}
	admin, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(context.Background()) })

	name := fmt.Sprintf("efiro_order_stats_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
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
	cfg.ConnConfig.RuntimeParams["timezone"] = "Europe/Moscow"
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestOrdersMarketplacePostgreSQL(t *testing.T) {
	pool := orderTestDB(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		CREATE SCHEMA ozon_order;
		CREATE TABLE ozon_order.posting (client_id text, posting_number text, order_id bigint, created_at timestamp);
		CREATE TABLE ozon_order.posting_item (posting_number text, offer_id text, quantity bigint, unit_price numeric(18,2));
		CREATE TABLE ozon_order.status (client_id text, posting_number text, ozon_status text);
		CREATE SCHEMA ozon_card;
		CREATE TABLE ozon_card.card (offer_id text, name text);
		CREATE SCHEMA wb_order;
		CREATE TABLE wb_order."order" (order_id bigint, nm_id bigint, seller_id uuid, price numeric(18,2), created_at timestamp);
		CREATE SCHEMA wb_card;
		CREATE TABLE wb_card.nomenclature (nm_id bigint, vendor_code text);
		CREATE TABLE wb_card.card (vendor_code text, title text);
		CREATE SCHEMA wb_common;
		CREATE TABLE wb_common.seller (id uuid, trade_mark text);
		CREATE SCHEMA "1688";
		CREATE TABLE "1688".card (offer_id bigint, sku_id bigint, image text);
		INSERT INTO ozon_order.posting VALUES
			('a','oz-1',1,'2026-12-10 10:00:00'), ('a','oz-2',2,'2026-12-09 10:00:00');
		INSERT INTO ozon_order.posting_item VALUES ('oz-1','1001-1',1,100), ('oz-2','1001-2',1,200);
		INSERT INTO ozon_card.card VALUES ('1001-1','Ozon SKU 1'), ('1001-2','Ozon SKU 2');
		INSERT INTO wb_card.nomenclature VALUES (101,'1002-3'), (102,'1003');
		INSERT INTO wb_card.card VALUES ('1002-3','WB SKU 3'), ('1003','WB without image');
		INSERT INTO "1688".card (offer_id, sku_id, image) VALUES
			(1001, 1, 'https://cdn.example.test/ozon-1.jpg'),
			(1001, 2, 'https://cdn.example.test/ozon-2.jpg'),
			(1002, 3, 'https://cdn.example.test/wb-3.jpg'),
			(1001, NULL, 'https://cdn.example.test/unrelated-base.jpg'),
			(1002, 999, 'https://cdn.example.test/unrelated-sku.jpg'),
			(1003, NULL, NULL);
		INSERT INTO ozon_order.status VALUES ('a','oz-1','delivered'), ('a','oz-2','delivering');
		INSERT INTO wb_order."order" (order_id, nm_id, price, created_at) VALUES
			(3,101,300,'2026-12-11 10:00:00'), (4,102,400,'2026-12-08 10:00:00');
	`)
	if err != nil {
		t.Fatal(err)
	}
	wantImages := map[uint64]string{
		1: "https://cdn.example.test/ozon-1.jpg",
		2: "https://cdn.example.test/ozon-2.jpg",
		3: "https://cdn.example.test/wb-3.jpg",
	}
	date := func(value string) time.Time {
		t.Helper()
		parsed, err := time.Parse(time.DateOnly, value)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	for _, tc := range []struct {
		name     string
		filter   Filter
		page     int
		pageSize int
		want     []uint64
	}{
		{name: "all marketplaces", page: 1, pageSize: 50, want: []uint64{3, 1, 2, 4}},
		{name: "Ozon order ID", filter: Filter{Id: 2}, page: 1, pageSize: 50, want: []uint64{2}},
		{name: "WB order ID", filter: Filter{Id: 3, Type: "WB"}, page: 1, pageSize: 50, want: []uint64{3}},
		{name: "ID with type status and dates", filter: Filter{Id: 1, Type: "OZ", Status: "delivered", DateFrom: date("2026-12-10"), DateTo: date("2026-12-11")}, page: 1, pageSize: 50, want: []uint64{1}},
		{name: "ID without status and with date range", filter: Filter{Id: 3, Type: "WB", Status: "no_status", DateFrom: date("2026-12-10"), DateTo: date("2026-12-12")}, page: 1, pageSize: 50, want: []uint64{3}},
		{name: "ID does not match marketplace", filter: Filter{Id: 1, Type: "WB"}, page: 1, pageSize: 50},
		{name: "unknown order ID", filter: Filter{Id: 999}, page: 1, pageSize: 50},
		{name: "date to excludes the selected day", filter: Filter{DateTo: date("2026-12-10")}, page: 1, pageSize: 50, want: []uint64{2, 4}},
		{name: "date to includes the preceding day", filter: Filter{DateTo: date("2026-12-11")}, page: 1, pageSize: 50, want: []uint64{1, 2, 4}},
		{name: "equal date boundaries return no rows", filter: Filter{DateFrom: date("2026-12-10"), DateTo: date("2026-12-10")}, page: 1, pageSize: 50},
		{name: "Ozon only", filter: Filter{Type: "OZ"}, page: 1, pageSize: 50, want: []uint64{1, 2}},
		{name: "WB only", filter: Filter{Type: "WB"}, page: 1, pageSize: 50, want: []uint64{3, 4}},
		{name: "type status and dates", filter: Filter{Type: "OZ", Status: "delivered", DateFrom: date("2026-12-10"), DateTo: date("2026-12-11")}, page: 1, pageSize: 50, want: []uint64{1}},
		{name: "WB without status and date range", filter: Filter{Type: "WB", Status: "no_status", DateFrom: date("2026-12-10"), DateTo: date("2026-12-12")}, page: 1, pageSize: 50, want: []uint64{3}},
		{name: "type filters before pagination", filter: Filter{Type: "WB"}, page: 2, pageSize: 1, want: []uint64{4}},
		{name: "all marketplaces second page", page: 2, pageSize: 1, want: []uint64{1}},
		{name: "no matches", filter: Filter{Type: "WB", Status: "delivered"}, page: 1, pageSize: 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := makeRepo(&pgfx.DB{Pool: pool})
			repo.pageSize = tc.pageSize
			result, err := makeService(repo).GetAll(ctx, tc.page, tc.filter)
			if err != nil || len(result.Data) != len(tc.want) {
				t.Fatalf("orders=%+v err=%v; want IDs=%v", result.Data, err, tc.want)
			}
			for i, row := range result.Data {
				if !row.OrderId.Valid || row.OrderId.Uint64 != tc.want[i] || (tc.filter.Type != "" && row.Type.String != tc.filter.Type) {
					t.Errorf("row=%+v; want ID=%d type=%q", row, tc.want[i], tc.filter.Type)
				}
				image, hasImage := wantImages[row.OrderId.Uint64]
				if row.Image.Valid != hasImage || row.Image.String != image {
					t.Errorf("order=%d image=%+v; want image=%q valid=%t", row.OrderId.Uint64, row.Image, image, hasImage)
				}
			}
		})
	}
}

func TestOrderStatsPostgreSQL(t *testing.T) {
	pool := orderTestDB(t)
	ctx := t.Context()
	// Only the isolated database created by orderTestDB is modified.
	_, err := pool.Exec(ctx, `
		CREATE SCHEMA ozon_order;
		CREATE TABLE ozon_order.posting (
			client_id text, posting_number text, order_id bigint, created_at timestamptz,
			PRIMARY KEY (client_id, posting_number)
		);
		CREATE TABLE ozon_order.status (
			client_id text, posting_number text, ozon_status text,
			PRIMARY KEY (client_id, posting_number)
		);
		CREATE TABLE ozon_order.posting_item (
			client_id text, posting_number text, quantity bigint, unit_price numeric(18,2)
		);
		CREATE SCHEMA wb_order;
		CREATE TABLE wb_order."order" (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(), order_id bigint UNIQUE, created_at timestamptz
		);
		CREATE TABLE wb_order.erp_state (order_id uuid PRIMARY KEY, status text);
		CREATE SCHEMA wb_card;
		CREATE TABLE wb_card.card (
			seller_id uuid, vendor_code text, PRIMARY KEY (seller_id, vendor_code)
		);
		CREATE SCHEMA ozon_card;
		CREATE TABLE ozon_card.card (offer_id text PRIMARY KEY);
		CREATE SCHEMA "1688";
		CREATE TABLE "1688".card (offer_id bigint, sku_id bigint);
		CREATE TABLE "1688".translated_card (offer_id bigint, sku_id bigint);
		CREATE SCHEMA jd;
		CREATE TABLE jd.card (sku_id bigint);
	`)
	if err != nil {
		t.Fatal(err)
	}
	service := makeService(makeRepo(&pgfx.DB{Pool: pool}))
	var todayString string
	if err := pool.QueryRow(ctx, "SELECT CURRENT_DATE::text").Scan(&todayString); err != nil {
		t.Fatal(err)
	}
	today, err := time.Parse(time.DateOnly, todayString)
	if err != nil {
		t.Fatal(err)
	}
	checkDaily := func(t *testing.T, wantCounts map[string][2]int64) {
		t.Helper()
		stats, err := service.GetOrderStats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(stats.Daily) != 30 {
			t.Fatalf("daily has %d days, want 30", len(stats.Daily))
		}
		for i, day := range stats.Daily {
			wantDate := today.AddDate(0, 0, i-29).Format(time.DateOnly)
			want := wantCounts[wantDate]
			if day.Date != wantDate || day.OrdersCount != want[0] || day.DeliveredCount != want[1] {
				t.Errorf("daily[%d] = %+v, want date=%s orders=%d delivered=%d", i, day, wantDate, want[0], want[1])
			}
		}
	}
	t.Run("empty database returns all thirty days with zero counts", func(t *testing.T) {
		checkDaily(t, nil)
	})
	t.Run("product count deduplicates SKU IDs across 1688 and JD", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			sql  string
			want int64
		}{
			{name: "empty tables", want: 0},
			{
				name: "raw cards use offer ID when SKU is missing",
				sql:  `INSERT INTO "1688".card VALUES (10, 100), (20, NULL), (30, 100)`,
				want: 2,
			},
			{
				name: "translated cards share SKU and fallback offer IDs with raw cards",
				sql:  `INSERT INTO "1688".translated_card VALUES (10, 100), (20, NULL), (40, 200)`,
				want: 3,
			},
			{
				name: "JD shares a SKU and adds one unique SKU; null is not counted",
				sql:  `INSERT INTO jd.card VALUES (100), (300), (300), (NULL)`,
				want: 4,
			},
			{
				name: "marketplace cards do not change the count",
				sql: `INSERT INTO wb_card.card VALUES ('00000000-0000-0000-0000-000000000001', 'marketplace-only');
					INSERT INTO ozon_card.card VALUES ('marketplace-only')`,
				want: 4,
			},
			{name: "JD only", sql: `TRUNCATE "1688".card, "1688".translated_card`, want: 2},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if tc.sql != "" {
					if _, err := pool.Exec(ctx, tc.sql); err != nil {
						t.Fatal(err)
					}
				}
				stats, err := service.GetOrderStats(ctx)
				if err != nil || stats.ProductsCount != tc.want {
					t.Fatalf("products_count = %d, err = %v; want %d", stats.ProductsCount, err, tc.want)
				}
			})
		}
	})

	_, err = pool.Exec(ctx, `
		INSERT INTO ozon_order.posting VALUES
			('a','first',1,CURRENT_DATE - interval '1 minute'),
			('a','last',1,CURRENT_DATE + interval '1 minute'),
			('a','split-1',2,CURRENT_DATE),
			('a','split-2',2,CURRENT_DATE),
			('a','same',3,CURRENT_DATE),
			('b','same',3,CURRENT_DATE),
			('a','unknown',4,CURRENT_DATE),
			('a','cancelled',5,CURRENT_DATE),
			('a','missing-1',6,CURRENT_DATE),
			('a','missing-2',6,CURRENT_DATE),
			('a','boundary',7,CURRENT_DATE - 29),
			('a','old',8,CURRENT_DATE - interval '29 days 1 second'),
			('a','future',9,CURRENT_DATE + 1),
			('a','old-split-1',10,CURRENT_DATE - 30),
			('a','old-split-2',10,CURRENT_DATE);
		INSERT INTO ozon_order.status
		SELECT client_id, posting_number,
			CASE WHEN posting_number = 'cancelled' THEN 'cancelled'
				WHEN posting_number = 'split-2' OR client_id = 'b' THEN 'delivering'
				ELSE 'delivered' END
		FROM ozon_order.posting WHERE posting_number NOT IN ('unknown','missing-2');
		INSERT INTO ozon_order.posting_item VALUES
			('a','split-1',2,10), ('a','split-1',3,20),
			('a','split-2',1,5), ('a','cancelled',3,7);
		INSERT INTO wb_order."order" (order_id, created_at) VALUES
			(3,CURRENT_DATE), (11,CURRENT_DATE), (12,CURRENT_DATE), (13,CURRENT_DATE),
			(14,CURRENT_DATE - 29), (15,CURRENT_DATE - interval '29 days 1 second'),
			(16,CURRENT_DATE + 1),
			(17,(CURRENT_DATE::timestamp AT TIME ZONE 'UTC') + interval '21 hours');
		INSERT INTO wb_order.erp_state
		SELECT id, CASE WHEN order_id = 11 THEN 'DELIVERING'
			WHEN order_id = 12 THEN 'CANCELLED' ELSE 'COMPLETED' END
		FROM wb_order."order" WHERE order_id <> 13;
	`)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("counts unique orders across marketplaces and accounts by creation day", func(t *testing.T) {
		checkDaily(t, map[string][2]int64{
			today.AddDate(0, 0, -29).Format(time.DateOnly): {2, 2},
			today.AddDate(0, 0, -1).Format(time.DateOnly):  {1, 1},
			todayString: {10, 2},
		})
	})
	t.Run("status counts use unique postings instead of item rows", func(t *testing.T) {
		stats, err := service.GetOrderStats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]int32{"delivered": 10, "delivering": 2, "cancelled": 1}
		if len(stats.Data) != len(want) {
			t.Fatalf("counts = %+v", stats.Data)
		}
		for _, row := range stats.Data {
			if count, ok := want[row.Status.String]; !ok || !row.Count.Valid || row.Count.Int32 != count {
				t.Errorf("unexpected count: %+v; want %d", row, count)
			}
		}
	})
	t.Run("existing sums are preserved", func(t *testing.T) {
		stats, err := service.GetOrderStats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]float64{"delivered": 80, "delivering": 5, "cancelled": 21}
		if len(stats.Data) != len(want) {
			t.Fatalf("sums = %+v", stats.Data)
		}
		for _, row := range stats.Data {
			if amount, ok := want[row.Status.String]; !ok || !row.Sum.Valid || row.Sum.Float64 != amount {
				t.Errorf("unexpected sum: %+v", row)
			}
		}
	})
}
