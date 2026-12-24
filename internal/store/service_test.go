package store

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

type testRepository struct {
	rows []Store
	err  error
}

func (r testRepository) GetStores(context.Context) ([]Store, error) {
	return r.rows, r.err
}

func TestGetAll(t *testing.T) {
	failure := errors.New("database unavailable")
	rows := []Store{{TradeMark: pgtype.Text{String: "WB shop", Valid: true}}}
	for _, tc := range []struct {
		name string
		repo testRepository
		want Stores
		err  error
	}{
		{name: "stores", repo: testRepository{rows: rows}, want: Stores{Data: rows}},
		{name: "no stores", want: Stores{Data: []Store{}}},
		{name: "database failure", repo: testRepository{err: failure}, err: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := makeService(tc.repo).GetAll(t.Context())
			if !errors.Is(err, tc.err) || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got=%+v err=%v; want=%+v err=%v", got, err, tc.want, tc.err)
			}
		})
	}
}
