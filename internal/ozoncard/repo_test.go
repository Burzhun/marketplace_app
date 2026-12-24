package ozoncard

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/uchaloop/pgfx"
)

func priceTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("OZON_PRICE_TEST_DATABASE_URL")
	if len(dsn) == 0 {
		t.Skip("OZON_PRICE_TEST_DATABASE_URL не задан")
	}

	ctx := t.Context()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}

	name := fmt.Sprintf("ozon_price_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		// Контекст теста к этому моменту отменён; очистка использует отдельный контекст.
		if _, err := admin.Exec(
			context.Background(),
			"DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)",
		); err != nil {
			t.Error(err)
		}
		admin.Close(context.Background())
	})

	_, err = pool.Exec(ctx, `
		CREATE SCHEMA ozon_card;
		CREATE TABLE ozon_card.card (
		    offer_id text PRIMARY KEY,
		    price numeric(18,2),
		    old_price numeric(18,2),
		    weight bigint,
		    weight_unit text,
		    updated_at timestamptz NOT NULL DEFAULT now()
		);
		CREATE TABLE ozon_card.price_queue (
		    offer_id text PRIMARY KEY REFERENCES ozon_card.card(offer_id),
		    cost numeric(18,2) NOT NULL CHECK (cost > 0),
		    created_at timestamptz NOT NULL DEFAULT now(),
		    attempt integer NOT NULL DEFAULT 0,
		    locked_at timestamptz NOT NULL DEFAULT now()
		);
		INSERT INTO ozon_card.card (offer_id, price, old_price, weight, weight_unit)
		VALUES ('offer',1,2,500,'g');
	`)
	if err != nil {
		t.Fatal(err)
	}

	return pool
}

func TestPriceQueueRepository(t *testing.T) {
	pool := priceTestDB(t)
	r := makeRepo(&pgfx.DB{Pool: pool})

	ctx := t.Context()
	for _, cost := range []int64{79, 80} {
		result, err := r.EnqueuePrice(ctx, "offer", decimal.NewFromInt(cost))
		if err != nil || result != "queued" {
			t.Fatalf("result=%s err=%v", result, err)
		}
	}

	var cost string
	if err := pool.QueryRow(ctx, "SELECT cost::text FROM ozon_card.price_queue").Scan(&cost); err != nil || cost != "80.00" {
		t.Fatalf("cost=%s err=%v", cost, err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE ozon_card.price_queue
		SET attempt = 1,
		    locked_at = now() + interval '6 minutes'
	`); err != nil {
		t.Fatal(err)
	}
	result, err := r.EnqueuePrice(ctx, "offer", decimal.NewFromInt(90))
	if err != nil || result != "busy" {
		t.Fatalf("result=%s err=%v", result, err)
	}
	if err := pool.QueryRow(ctx, "SELECT cost::text FROM ozon_card.price_queue").Scan(&cost); err != nil || cost != "80.00" {
		t.Fatalf("active job changed cost=%s err=%v", cost, err)
	}
	result, err = r.EnqueuePrice(ctx, "missing", decimal.NewFromInt(79))
	if err != nil || result != "missing" {
		t.Fatalf("result=%s err=%v", result, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE ozon_card.price_queue SET locked_at=now()-interval '1 second'"); err != nil {
		t.Fatal(err)
	}
	result, err = r.EnqueuePrice(ctx, "offer", decimal.NewFromInt(90))
	if err != nil || result != "queued" {
		t.Fatalf("result=%s err=%v", result, err)
	}

	var attempt int
	if err := pool.QueryRow(ctx, "SELECT attempt FROM ozon_card.price_queue").Scan(&attempt); err != nil || attempt != 0 {
		t.Fatalf("attempt=%d err=%v", attempt, err)
	}
}

func TestEnqueuePriceWhileWorkerClaims(t *testing.T) {
	pool := priceTestDB(t)
	ctx := t.Context()
	r := makeRepo(&pgfx.DB{Pool: pool})
	result, err := r.EnqueuePrice(ctx, "offer", decimal.NewFromInt(79))
	if err != nil || result != "queued" {
		t.Fatalf("result=%s err=%v", result, err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())

	// Воркер держит блокировку строки до фиксации захвата очереди.
	_, err = tx.Exec(ctx, `
		UPDATE ozon_card.price_queue
		SET attempt = attempt + 1,
		    locked_at = now() + interval '6 minutes'
		WHERE offer_id = 'offer'
	`)
	if err != nil {
		t.Fatal(err)
	}

	type response struct {
		result string
		err    error
	}
	done := make(chan response, 1)
	go func() {
		result, err := r.EnqueuePrice(ctx, "offer", decimal.NewFromInt(90))
		done <- response{
			result: result,
			err:    err,
		}
	}()

	// Ждём реального конфликта блокировок, а не рассчитываем на порядок горутин.
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	waiting := false
	for !waiting {
		select {
		case <-deadline.C:
			t.Fatal("запрос API не дождался блокировки воркера")
		case <-ticker.C:
			err = pool.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM pg_stat_activity
		    WHERE datname = current_database() AND
		        wait_event_type = 'Lock' AND
		        query LIKE '%WITH queued AS%'
		)
	`).Scan(&waiting)
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case response := <-done:
		if response.err != nil || response.result != "busy" {
			t.Fatalf("result=%s err=%v", response.result, response.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("запрос API не завершился после фиксации захвата")
	}

	var preserved bool
	err = pool.QueryRow(ctx, `
		SELECT cost = 79 AND
		    attempt = 1 AND
		    locked_at > now()
		FROM ozon_card.price_queue
		WHERE offer_id = 'offer'
	`).Scan(&preserved)
	if err != nil || !preserved {
		t.Fatalf("активное задание изменено: preserved=%v err=%v", preserved, err)
	}
}
