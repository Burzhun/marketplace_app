package card1688

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/uchaloop/pgfx"
)

type lookupRepository struct {
	cardID  string
	card    Card
	cardErr error
	rows    []Card
	asked   []int64
	skuID   *int64
}

func (r *lookupRepository) FetchCards(_ context.Context, ids []int64, skuID *int64) ([]Card, error) {
	r.skuID = skuID
	r.asked = append([]int64(nil), ids...)
	return r.rows, nil
}

func (r *lookupRepository) FetchAllCards(_ context.Context, _ int) ([]Card, error) {
	return r.rows, nil
}

func (r *lookupRepository) FetchCardByID(_ context.Context, id string) (Card, error) {
	r.cardID = id
	return r.card, r.cardErr
}

func TestGetCardByID(t *testing.T) {
	const id = "550e8400-e29b-41d4-a716-446655440000"
	card := Card{ID: pgtype.Text{String: id, Valid: true}, Title: "Product"}
	wantCard := card
	wantCard.DimensionUnit = "mm"
	wantCard.WeightUnit = "g"
	failure := errors.New("database unavailable")
	for _, tc := range []struct {
		name    string
		id      string
		card    Card
		repoErr error
		want    Card
		wantErr error
	}{
		{name: "found", id: id, card: card, want: wantCard},
		{name: "trimmed ID", id: " " + id + " ", card: card, want: wantCard},
		{name: "not found", id: id, repoErr: pgx.ErrNoRows, wantErr: ErrCardNotFound},
		{name: "wrapped not found", id: id, repoErr: fmt.Errorf("lookup: %w", pgx.ErrNoRows), wantErr: ErrCardNotFound},
		{name: "database error", id: id, repoErr: failure, wantErr: failure},
		{name: "multiple rows", id: id, repoErr: pgx.ErrTooManyRows, wantErr: pgx.ErrTooManyRows},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &lookupRepository{card: tc.card, cardErr: tc.repoErr}
			result, err := makeService(repo).GetByID(t.Context(), tc.id)
			if !errors.Is(err, tc.wantErr) || !reflect.DeepEqual(result, tc.want) || repo.cardID != id {
				t.Fatalf("result=%+v id=%s err=%v; want=%+v err=%v", result, repo.cardID, err, tc.want, tc.wantErr)
			}
		})
	}
	for _, id := range []string{"", " "} {
		repo := &lookupRepository{}
		_, err := makeService(repo).GetByID(t.Context(), id)
		if err != ErrInvalidCardID || repo.cardID != "" {
			t.Fatalf("id=%q err=%v", id, err)
		}
	}
}

func TestGetCardsByOfferID(t *testing.T) {
	cases := []struct {
		name        string
		offerID     int64
		rows        []Card
		wantSKUJSON []string
	}{
		{
			name:    "all SKU rows for one offer",
			offerID: 10,
			rows: []Card{
				{
					OfferID: 10,
					SKUID: pgtype.Int8{
						Int64: 101,
						Valid: true,
					},
				},
				{
					OfferID: 10,
					SKUID: pgtype.Int8{
						Int64: 102,
						Valid: true,
					},
				},
			},
			wantSKUJSON: []string{"101", "102"},
		},
		{
			name:        "one row without SKU",
			offerID:     20,
			rows:        []Card{{OfferID: 20}},
			wantSKUJSON: []string{"null"},
		},
		{
			name:    "unknown offer returns empty array",
			offerID: 999,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &lookupRepository{rows: tc.rows}

			got, err := makeService(repo).Get(context.Background(), []int64{tc.offerID}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(repo.asked, []int64{tc.offerID}) {
				t.Fatalf("repository IDs=%v", repo.asked)
			}
			if got.Data == nil || len(got.Data) != len(tc.rows) {
				t.Fatalf("data=%#v", got.Data)
			}
			for _, row := range got.Data {
				if row.DimensionUnit != "mm" || row.WeightUnit != "g" {
					t.Fatalf("unexpected units: %+v", row)
				}
			}

			raw, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if len(tc.rows) == 0 && string(raw) != `{"data":[]}` {
				t.Fatalf("empty response=%s", raw)
			}
			var response struct {
				Data []struct {
					SKUID json.RawMessage `json:"sku_id"`
				} `json:"data"`
			}
			if err := json.Unmarshal(raw, &response); err != nil {
				t.Fatal(err)
			}
			for i, row := range response.Data {
				if string(row.SKUID) != tc.wantSKUJSON[i] {
					t.Fatalf("row %d sku_id=%s", i, row.SKUID)
				}
			}
		})
	}
}

func TestGetPreservesSKUValuesAndAddsUnits(t *testing.T) {
	var length, weight pgtype.Numeric
	if err := length.Scan("125.5"); err != nil {
		t.Fatal(err)
	}

	if err := weight.Scan("250"); err != nil {
		t.Fatal(err)
	}

	repo := &lookupRepository{rows: []Card{{
		OfferID: 10,
		SKUID: pgtype.Int8{
			Int64: 101,
			Valid: true,
		},
		Image: pgtype.Text{
			String: "https://example.test/sku.jpg",
			Valid:  true,
		},
		Length: length,
		Weight: weight,
	}, {
		OfferID: 10,
		SKUID: pgtype.Int8{
			Int64: 102,
			Valid: true,
		},
	}}}

	result, err := makeService(repo).Get(context.Background(), []int64{10}, nil)
	if err != nil {
		t.Fatal(err)
	}

	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}

	var response struct {
		Data []map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}

	if len(response.Data) != 2 {
		t.Fatalf("SKU count changed: %s", raw)
	}

	first, second := response.Data[0], response.Data[1]
	if string(first["image"]) != `"https://example.test/sku.jpg"` || string(first["length"]) != "125.5" || string(first["weight"]) != "250" {
		t.Fatalf("values changed: %s", raw)
	}

	if string(second["image"]) != "null" || string(second["length"]) != "null" || string(second["weight"]) != "null" {
		t.Fatalf("nullable values changed: %s", raw)
	}

	for _, row := range response.Data {
		if string(row["dimension_unit"]) != `"mm"` || string(row["weight_unit"]) != `"g"` {
			t.Fatalf("incorrect units: %s", raw)
		}

		if _, exists := row["images"]; exists {
			t.Fatalf("obsolete images field: %s", raw)
		}
	}
}

func TestGetCardSKUFilter(t *testing.T) {
	skuID := int64(20)
	repo := &lookupRepository{}
	result, err := makeService(repo).Get(t.Context(), []int64{10}, &skuID)
	if err != nil || repo.skuID == nil || *repo.skuID != skuID || result.Data == nil || len(result.Data) != 0 {
		t.Fatalf("result=%+v sku=%v err=%v", result, repo.skuID, err)
	}
}

func TestCardSKUPostgreSQL(t *testing.T) {
	dsn := os.Getenv("CARD1688_TEST_DATABASE_URL")
	if len(dsn) == 0 {
		t.Skip("CARD1688_TEST_DATABASE_URL не задан: нужна локальная тестовая PostgreSQL")
	}

	ctx := t.Context()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)

	name := fmt.Sprintf("efiro_card_sku_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	}()

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	// Изолированная схема проверяет выборку вариантов без обращения к рабочей БД.
	const schema = `
		CREATE SCHEMA "1688";
		CREATE TABLE "1688".card (
		    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		    offer_id bigint NOT NULL,
		    sku_id bigint,
		    title text NOT NULL DEFAULT 'Товар',
		    category_id bigint,
		    price numeric(18, 2),
		    image text,
		    description_images text[],
		    length numeric,
		    width numeric,
		    height numeric,
		    weight numeric,
		    attributes jsonb
		);
		INSERT INTO "1688".card (offer_id, sku_id)
		VALUES (10, 20), (10, 21), (30, 20), (40, NULL);
	`
	if _, err := pool.Exec(ctx, schema); err != nil {
		t.Fatal(err)
	}

	service := makeService(makeRepo(&pgfx.DB{Pool: pool}))
	skuID := int64(20)
	for _, tc := range []struct {
		name   string
		offers []int64
		sku    *int64
		count  int
	}{
		{
			name:   "все SKU",
			offers: []int64{10},
			count:  2,
		},
		{
			name:   "точная пара",
			offers: []int64{10},
			sku:    &skuID,
			count:  1,
		},
		{
			name:   "другой товар",
			offers: []int64{30},
			sku:    &skuID,
			count:  1,
		},
		{
			name:   "товар без SKU",
			offers: []int64{40},
			count:  1,
		},
		{
			name:   "SKU отсутствует",
			offers: []int64{40},
			sku:    &skuID,
			count:  0,
		},
		{
			name:   "товар отсутствует",
			offers: []int64{50},
			sku:    &skuID,
			count:  0,
		},
		{
			name:   "пакетная выборка",
			offers: []int64{10, 30, 40, 10, 30},
			count:  4,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := service.Get(ctx, tc.offers, tc.sku)
			if err != nil || result.Data == nil || len(result.Data) != tc.count {
				t.Fatalf("result=%+v err=%v", result, err)
			}

			for _, card := range result.Data {
				if tc.sku != nil && (!card.SKUID.Valid || card.SKUID.Int64 != *tc.sku || card.OfferID != tc.offers[0]) {
					t.Fatalf("неверная пара: %+v", card)
				}
			}
		})
	}

	t.Run("catalog cards provide paged titles prices and images with string IDs", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			TRUNCATE "1688".card;
			ALTER TABLE "1688".card ALTER COLUMN id DROP IDENTITY;
			ALTER TABLE "1688".card ALTER COLUMN id TYPE text USING id::text;
			CREATE TABLE "1688".translated_card (offer_id bigint, sku_id bigint, title text);
			CREATE TABLE "1688".category_map (leaf_category_id bigint, name text);
			CREATE SCHEMA ozon_card;
			CREATE TABLE ozon_card.product (offer_id text, product_id bigint);
			CREATE TABLE ozon_card.price (product_id bigint, price numeric(18,2), markup numeric(18,2));
			CREATE SCHEMA wb_card;
			CREATE TABLE wb_card.nomenclature (vendor_code text, nm_id bigint, seller_id uuid);
			CREATE SCHEMA wb_common;
			CREATE TABLE wb_common.seller (id uuid PRIMARY KEY, trade_mark text);
			CREATE TABLE wb_card.price (nm_id bigint, price numeric(18,2), markup numeric(18,2));
			CREATE TABLE wb_card.stock (nm_id bigint, amount integer);
			CREATE SCHEMA ozon_order;
			CREATE TABLE ozon_order.posting_item (offer_id text, quantity bigint, unit_price numeric(18,2));
			CREATE SCHEMA wb_order;
			CREATE TABLE wb_order."order" (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), nm_id bigint, price numeric(18,2));
			INSERT INTO "1688".card (id, offer_id, sku_id, title, price, image)
			SELECT (8000000000 + n)::text, 1000 + n, n, 'Исходный товар ' || n,
				12.50, 'https://cdn.example.test/' || n || '.jpg'
			FROM generate_series(1, 51) AS cards(n);
			INSERT INTO "1688".translated_card (offer_id, sku_id, title) VALUES
				(1001, 1, 'Переведённый товар 1'),
				(1002, 2, NULL),
				(1003, 999, 'Перевод другого SKU');
			INSERT INTO ozon_card.product (offer_id, product_id) VALUES
				('1001-1', 9101), ('1002-2', 9102);
			INSERT INTO wb_common.seller (id, trade_mark) VALUES
				('00000000-0000-0000-0000-000000000001', 'WB Shop One'),
				('00000000-0000-0000-0000-000000000002', 'WB Shop Two');
			INSERT INTO wb_card.nomenclature (vendor_code, nm_id, seller_id) VALUES
				('1001-1', 9001, '00000000-0000-0000-0000-000000000001'),
				('1003-3', 9003, '00000000-0000-0000-0000-000000000002'),
				('1004-4', 9004, '00000000-0000-0000-0000-000000000003');
			INSERT INTO ozon_card.price (product_id, price, markup) VALUES
				(9101, 20.25, 12.50), (9999, 999, 999);
			INSERT INTO wb_card.price (nm_id, price, markup) VALUES (9001, 30.50, 0);
			INSERT INTO wb_card.stock (nm_id, amount) VALUES (9001, 70), (9999, 999);
			INSERT INTO ozon_order.posting_item (offer_id, quantity, unit_price) VALUES
				('1001-1', 2, 10.50), ('1001-1', 3, 7), ('1002-2', 2, 10.25),
				('unrelated', 10, 999);
			INSERT INTO wb_order."order" (nm_id, price) VALUES
				(9001, 15.25), (9001, 18.50), (9003, 25.25), (9999, 999);
		`)
		if err != nil {
			t.Fatal(err)
		}
		first, err := service.GetAll(ctx, 1)
		if err != nil || len(first.Data) != 50 {
			t.Fatalf("first page has %d cards, err=%v", len(first.Data), err)
		}
		card := first.Data[0]
		price, err := card.Price.Float64Value()
		if err != nil || !price.Valid || price.Float64 != 12.5 ||
			card.ID.String != "8000000001" || !card.ID.Valid || card.OfferID != 1001 ||
			card.Title != "Переведённый товар 1" || !card.Image.Valid ||
			card.Image.String != "https://cdn.example.test/1.jpg" {
			t.Fatalf("catalog card=%+v price=%+v err=%v", card, price, err)
		}
		ozonPrice, err := card.OzonPrice.Float64Value()
		if err != nil || !ozonPrice.Valid || ozonPrice.Float64 != 20.25 {
			t.Fatalf("Ozon price=%+v err=%v", ozonPrice, err)
		}
		wbPrice, err := card.WBPrice.Float64Value()
		if err != nil || !wbPrice.Valid || wbPrice.Float64 != 30.5 {
			t.Fatalf("WB price=%+v err=%v", wbPrice, err)
		}
		ozonMarkup, err := card.OzonMarkup.Float64Value()
		if err != nil || !ozonMarkup.Valid || ozonMarkup.Float64 != 12.5 {
			t.Fatalf("Ozon markup=%+v err=%v", ozonMarkup, err)
		}
		wbMarkup, err := card.WBMarkup.Float64Value()
		if err != nil || !wbMarkup.Valid || wbMarkup.Float64 != 0 {
			t.Fatalf("WB markup=%+v err=%v", wbMarkup, err)
		}
		wantOrderTotals := map[int64]struct {
			count int64
			sum   float64
		}{
			1001: {count: 4, sum: 75.75}, // Two Ozon item rows (42) and two WB orders (33.75).
			1002: {count: 1, sum: 20.50}, // Ozon only.
			1003: {count: 1, sum: 25.25}, // WB only.
		}
		wantSellersCount := map[int64]int64{1001: 1, 1003: 1, 1004: 1}
		for i, card := range first.Data {
			if card.OfferID != int64(1001+i) {
				t.Errorf("unexpected source or order: offer_id=%d", card.OfferID)
			}
			want := wantOrderTotals[card.OfferID]
			sum, err := card.OrdersSum.Float64Value()
			if err != nil || !card.OrdersCount.Valid || card.OrdersCount.Int64 != want.count ||
				!sum.Valid || sum.Float64 != want.sum {
				t.Errorf("offer_id=%d orders_count=%+v orders_sum=%+v err=%v; want count=%d sum=%.2f",
					card.OfferID, card.OrdersCount, card.OrdersSum, err, want.count, want.sum)
			}
			if i > 0 && (card.OzonPrice.Valid || card.WBPrice.Valid) {
				t.Errorf("offer_id=%d has unexpected marketplace prices: Ozon=%+v WB=%+v",
					card.OfferID, card.OzonPrice, card.WBPrice)
			}
			count, found := wantSellersCount[card.OfferID]
			if card.SellersCount.Valid != found || card.SellersCount.Int64 != count {
				t.Errorf("offer_id=%d sellers_count=%+v; want count=%d valid=%t",
					card.OfferID, card.SellersCount, count, found)
			}
			if i > 0 && (card.OzonMarkup.Valid || card.WBMarkup.Valid) {
				t.Errorf("offer_id=%d has unexpected marketplace markup: Ozon=%+v WB=%+v",
					card.OfferID, card.OzonMarkup, card.WBMarkup)
			}
		}
		if first.Data[1].Title != "Исходный товар 2" || first.Data[2].Title != "Исходный товар 3" {
			t.Fatalf("title fallback changed: second=%q third=%q", first.Data[1].Title, first.Data[2].Title)
		}
		second, err := service.GetAll(ctx, 2)
		if err != nil || len(second.Data) != 1 || second.Data[0].OfferID != 1051 {
			t.Fatalf("second page=%+v err=%v", second, err)
		}
		last, err := service.GetAll(ctx, 3)
		if err != nil || len(last.Data) != 0 {
			t.Fatalf("last page=%+v err=%v", last, err)
		}
		detail, err := service.GetByID(ctx, "8000000051")
		if err != nil || detail.ID.String != "8000000051" || detail.OfferID != 1051 || detail.Image.String != "https://cdn.example.test/51.jpg" {
			t.Fatalf("detail=%+v err=%v", detail, err)
		}
		if detail.StoresData == nil || len(detail.StoresData) != 0 {
			t.Fatalf("stores for an unlisted card=%+v; want an empty array", detail.StoresData)
		}
		missing, err := service.GetByID(ctx, "999")
		if !errors.Is(err, ErrCardNotFound) {
			t.Fatalf("missing=%+v err=%v", missing, err)
		}
		repo := makeRepo(&pgfx.DB{Pool: pool})
		row, err := repo.FetchCardByID(ctx, "8000000051")
		if err != nil || row.ID.String != "8000000051" || row.OfferID != 1051 {
			t.Fatalf("single card=%+v err=%v", row, err)
		}
		if _, err := repo.FetchCardByID(ctx, "999"); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("missing card error=%v; want pgx.ErrNoRows", err)
		}
		t.Run("details include stores with prices and stock", func(t *testing.T) {
			detail, err := service.GetByID(ctx, "8000000001")
			if err != nil || len(detail.StoresData) != 1 {
				t.Fatalf("detail=%+v err=%v", detail, err)
			}
			raw, err := json.Marshal(detail)
			if err != nil {
				t.Fatal(err)
			}
			var response struct {
				Stores []map[string]any `json:"stores"`
			}
			if err := json.Unmarshal(raw, &response); err != nil {
				t.Fatal(err)
			}
			want := []map[string]any{{"seller_name": "WB Shop One", "platform": "wb", "price": 30.5, "amount": float64(70)}}
			if !reflect.DeepEqual(response.Stores, want) {
				t.Fatalf("stores=%+v; want=%+v", response.Stores, want)
			}
			detail, err = service.GetByID(ctx, "8000000003")
			if err != nil || len(detail.StoresData) != 1 || detail.StoresData[0].Price.Valid || detail.StoresData[0].Amount.Valid {
				t.Fatalf("store without price or stock=%+v err=%v", detail.StoresData, err)
			}
		})
		t.Run("store lookup preserves int64 IDs and supports a missing SKU", func(t *testing.T) {
			_, err := pool.Exec(ctx, `
				INSERT INTO "1688".card (id, offer_id, sku_id) VALUES
					('large-ids', 9223372036854775807, 9223372036854775806),
					('no-sku', 77, NULL);
				INSERT INTO wb_card.nomenclature (vendor_code, nm_id, seller_id) VALUES
					('9223372036854775807-9223372036854775806', 9010, '00000000-0000-0000-0000-000000000001'),
					('77', 9011, '00000000-0000-0000-0000-000000000002');
				INSERT INTO wb_card.price (nm_id, price) VALUES (9010, 0), (9011, 5);
				INSERT INTO wb_card.stock (nm_id, amount) VALUES (9010, 0), (9011, 3);
			`)
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				id     string
				name   string
				price  float64
				amount int32
			}{
				{id: "large-ids", name: "WB Shop One"},
				{id: "no-sku", name: "WB Shop Two", price: 5, amount: 3},
			} {
				detail, err := service.GetByID(ctx, tc.id)
				if err != nil || len(detail.StoresData) != 1 {
					t.Fatalf("id=%s detail=%+v err=%v", tc.id, detail, err)
				}
				store := detail.StoresData[0]
				price, priceErr := store.Price.Float64Value()
				if store.SellerName.String != tc.name || priceErr != nil ||
					!price.Valid || !store.Amount.Valid || price.Float64 != tc.price || store.Amount.Int32 != tc.amount {
					t.Fatalf("id=%s store=%+v price=%+v err=%v", tc.id, store, price, priceErr)
				}
			}
		})
		t.Run("store query errors are returned", func(t *testing.T) {
			if _, err := pool.Exec(ctx, `DROP TABLE wb_card.stock`); err != nil {
				t.Fatal(err)
			}
			if _, err := service.GetByID(ctx, "8000000001"); err == nil {
				t.Fatal("expected the store query error to be returned")
			}
		})

	})
}
