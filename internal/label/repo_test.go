package label

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/uchaloop/pgfx"
)

func TestSupplyDocumentRepository(t *testing.T) {
	dsn := os.Getenv("LABEL_TEST_DATABASE_URL")
	if len(dsn) == 0 {
		t.Skip("LABEL_TEST_DATABASE_URL не задан: нужна локальная тестовая PostgreSQL")
	}

	ctx := t.Context()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)

	name := fmt.Sprintf("efiro_supply_document_test_%d", time.Now().UnixNano())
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

	// Структура таблиц соответствует wb_order; рабочая база не используется.
	const schema = `
		CREATE SCHEMA wb_order;
		CREATE TABLE wb_order.supply (
		    id uuid PRIMARY KEY,
		    erp_supply_id text NOT NULL UNIQUE,
		    wb_supply_id text NOT NULL UNIQUE,
		    created_at timestamptz NOT NULL DEFAULT now()
		);
		CREATE TABLE wb_order.supply_document (
		    supply_id uuid PRIMARY KEY REFERENCES wb_order.supply,
		    file bytea NOT NULL,
		    mime_type text NOT NULL,
		    updated_at timestamptz NOT NULL DEFAULT now()
		);
		INSERT INTO wb_order.supply (id, erp_supply_id, wb_supply_id)
		VALUES
		    ('11111111-1111-1111-1111-111111111111', 'ERP-1', 'WB-1'),
		    ('22222222-2222-2222-2222-222222222222', 'WB-1', 'ERP-1'),
		    ('33333333-3333-3333-3333-333333333333', 'ERP-empty', 'WB-empty');
	`
	if _, err := pool.Exec(ctx, schema); err != nil {
		t.Fatal(err)
	}

	first := []byte("\x89PNG\r\n\x1a\nfirst")
	second := []byte("\x89PNG\r\n\x1a\nsecond")
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO wb_order.supply_document (supply_id, file, mime_type)
		 VALUES
		     ('11111111-1111-1111-1111-111111111111', $1, 'image/png'),
		     ('22222222-2222-2222-2222-222222222222', $2, 'image/png')`,
		first,
		second,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `
 CREATE TABLE wb_order."order" (id uuid PRIMARY KEY, order_id bigint UNIQUE);
 CREATE TABLE wb_order.label (order_id uuid PRIMARY KEY, file bytea);
 INSERT INTO wb_order."order" VALUES ('00000000-0000-0000-0000-000000000001',123);
 INSERT INTO wb_order.label VALUES ('00000000-0000-0000-0000-000000000001','label');
 `); err != nil {
		t.Fatal(err)
	}
	t.Run("WB label numeric identity", func(t *testing.T) {
		r := makeRepo(&pgfx.DB{Pool: pool})
		for _, value := range []string{"123", "0123", "+123", " 123", "abc", "9223372036854775808"} {
			data, err := r.FetchLabel(ctx, 2, value)
			if value == "123" {
				if err != nil || string(data) != "label" {
					t.Fatalf("data=%q err=%v", data, err)
				}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("value=%q err=%v", value, err)
			}
		}
	})

	r := makeRepo(&pgfx.DB{Pool: pool})
	t.Run("Ozon account lookup", func(t *testing.T) {
		defer func() {
			if _, err := pool.Exec(ctx, "DROP SCHEMA ozon_order CASCADE"); err != nil {
				t.Error(err)
			}
		}()
		_, err := pool.Exec(ctx, `CREATE SCHEMA ozon_order;
            CREATE TABLE ozon_order.posting (client_id text, posting_number text, PRIMARY KEY(client_id,posting_number));
            CREATE TABLE ozon_order.label (client_id text, platform_id integer, posting_number text, type text, content bytea);
            INSERT INTO ozon_order.posting VALUES ('a','unique'),('a','same'),('b','same'),('a','pending');
            INSERT INTO ozon_order.label VALUES ('a',1,'unique','big_label','big'),('a',1,'unique','small_label','small'),('a',1,'same','big_label','private');`)
		if err != nil {
			t.Fatal(err)
		}
		data, err := r.FetchLabel(ctx, 1, "unique")
		if err != nil || string(data) != "big" {
			t.Fatalf("label=%q error=%v", data, err)
		}
		data, err = r.FetchLabel(ctx, 1, "same")
		if !errors.Is(err, ErrAmbiguous) || len(data) != 0 {
			t.Fatalf("ambiguous posting disclosed label: %q, %v", data, err)
		}
		_, err = r.FetchLabel(ctx, 1, "pending")
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("pending label: %v", err)
		}
	})

	for _, tc := range []struct {
		name string
		id   string
		wb   bool
		want []byte
	}{
		{
			name: "ERP first",
			id:   "ERP-1",
			want: first,
		},
		{
			name: "WB first",
			id:   "WB-1",
			wb:   true,
			want: first,
		},
		{
			name: "ERP overlapping ID",
			id:   "WB-1",
			want: second,
		},
		{
			name: "WB overlapping ID",
			id:   "ERP-1",
			wb:   true,
			want: second,
		},
		{
			name: "ERP document pending",
			id:   "ERP-empty",
		},
		{
			name: "WB document pending",
			id:   "WB-empty",
			wb:   true,
		},
		{
			name: "ERP missing supply",
			id:   "unknown",
		},
		{
			name: "WB missing supply",
			id:   "unknown",
			wb:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fetch := r.FetchSupplyDocumentByERP
			if tc.wb {
				fetch = r.FetchSupplyDocumentByWB
			}

			content, err := fetch(ctx, tc.id)
			if tc.want == nil {
				if !errors.Is(err, pgx.ErrNoRows) {
					t.Fatalf("error = %v, want pgx.ErrNoRows", err)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(content, tc.want) {
				t.Fatalf("content = %q, want %q", content, tc.want)
			}
		})
	}
	t.Run("Ozon documents", func(t *testing.T) {
		testOzonDocuments(t, pool)
		// Повторные связи одной перевозки не должны дублировать документ.
		if _, err := pool.Exec(ctx, `INSERT INTO ozon_order.supply_posting VALUES ('a','same','supply')`); err != nil {
			t.Fatal(err)
		}
		for _, isContentIncluded := range []bool{false, true} {
			doc, err := r.FetchOzonSupplyDocument(ctx, "a", "supply", isContentIncluded)
			if err != nil || doc.CarriageID != 101 {
				t.Fatalf("duplicate links: doc=%+v err=%v", doc, err)
			}
		}
		// Другая перевозка той же поставки должна остаться ошибкой.
		if _, err := pool.Exec(ctx, `INSERT INTO ozon_order.carriage_posting VALUES
          ('10000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000001','supply')`); err != nil {
			t.Fatal(err)
		}
		for _, isContentIncluded := range []bool{false, true} {
			if _, err := r.FetchOzonSupplyDocument(ctx, "a", "supply", isContentIncluded); err == nil {
				t.Fatal("multiple carriages accepted")
			}
		}
	})

}

func testOzonDocuments(t *testing.T, pool *pgxpool.Pool) {
	ctx := t.Context()
	// Совпадающие внешние номера проверяют изоляцию по аккаунту на реальном SQL.
	if _, err := pool.Exec(ctx, `
        CREATE SCHEMA ozon_order;
        CREATE TABLE ozon_order.posting(id uuid PRIMARY KEY,client_id text,posting_number text,
            UNIQUE(client_id,posting_number));
        CREATE TABLE ozon_order.supply_posting(client_id text,posting_number text,supply_id text);
        CREATE TABLE ozon_order.carriage(id uuid PRIMARY KEY,client_id text,carriage_id bigint,state text,containers_count integer);
        CREATE TABLE ozon_order.carriage_posting(carriage_id uuid,order_id uuid,supply_id text);
        CREATE TABLE ozon_order.carriage_document(carriage_id uuid PRIMARY KEY,content bytea);
        INSERT INTO ozon_order.posting VALUES
            ('00000000-0000-0000-0000-000000000001','a','same'),
            ('00000000-0000-0000-0000-000000000002','b','same'),
            ('00000000-0000-0000-0000-000000000003','a','waiting'),
            ('00000000-0000-0000-0000-000000000004','a','pending');
        INSERT INTO ozon_order.supply_posting VALUES
            ('a','same','supply'),('b','same','supply'),('a','waiting','waiting'),('a','pending','pending');
        INSERT INTO ozon_order.carriage VALUES
            ('10000000-0000-0000-0000-000000000001','a',101,'confirmed',1),
            ('10000000-0000-0000-0000-000000000002','b',202,'confirmed',1),
            ('10000000-0000-0000-0000-000000000003','a',303,'confirmed',1);
        INSERT INTO ozon_order.carriage_posting VALUES
            ('10000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000001','supply'),
            ('10000000-0000-0000-0000-000000000002','00000000-0000-0000-0000-000000000002','supply'),
            ('10000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000004','pending');
        INSERT INTO ozon_order.carriage_document VALUES
            ('10000000-0000-0000-0000-000000000001',convert_to('%PDF-a','UTF8')),
            ('10000000-0000-0000-0000-000000000002',convert_to('%PDF-b','UTF8'));
    `); err != nil {
		t.Fatal(err)
	}

	s := MakeService(makeRepo(&pgfx.DB{Pool: pool}))
	for _, tc := range []struct {
		clientID  string
		supplyID  string
		id        int64
		state     string
		content   string
		isMissing bool
	}{
		{
			clientID: "a",
			supplyID: "supply",
			id:       101,
			state:    "confirmed",
			content:  "%PDF-a",
		},
		{
			clientID: "b",
			supplyID: "supply",
			id:       202,
			state:    "confirmed",
			content:  "%PDF-b",
		},
		{
			clientID: "a",
			supplyID: "waiting",
			state:    "waiting_allocation",
		},
		{
			clientID: "a",
			supplyID: "pending",
			id:       303,
			state:    "confirmed",
		},
		{
			clientID:  "b",
			supplyID:  "pending",
			isMissing: true,
		},
		{
			clientID:  "a",
			supplyID:  "unknown",
			isMissing: true,
		},
	} {
		for _, isContentIncluded := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%s/content=%t", tc.clientID, tc.supplyID, isContentIncluded), func(t *testing.T) {
				doc, err := s.GetOzonSupplyDocument(ctx, tc.clientID, tc.supplyID, isContentIncluded)
				if tc.isMissing {
					if !errors.Is(err, ErrSupplyDocumentNotFound) {
						t.Fatalf("missing document: %v", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}

				if doc.CarriageID != tc.id || doc.State != tc.state || doc.IsReady != (len(tc.content) > 0) || doc.Scope != "carriage" {
					t.Fatalf("unexpected metadata: %+v", doc)
				}
				if isContentIncluded && string(doc.Content) != tc.content || !isContentIncluded && len(doc.Content) > 0 {
					t.Fatalf("unexpected content: %q", doc.Content)
				}
			})
		}
	}
}
