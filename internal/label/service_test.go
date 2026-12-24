package label_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"efiro-api/internal/label"
	"efiro-api/internal/label/mocks"

	"github.com/jackc/pgx/v5"
	"go.uber.org/mock/gomock"
)

func TestServiceGetReturnsContent(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockRepository(ctrl)
	repo.EXPECT().FetchLabel(gomock.Any(), 1, "posting-1").Return([]byte("%PDF"), nil)

	content, err := label.MakeService(repo).Get(context.Background(), 1, "posting-1")
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "%PDF" {
		t.Fatalf("content: got %q", content)
	}
}

func TestServiceGetMapsNoRowsToNotFound(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockRepository(ctrl)
	repo.EXPECT().FetchLabel(gomock.Any(), 1, "missing").Return(nil, pgx.ErrNoRows)

	_, err := label.MakeService(repo).Get(context.Background(), 1, "missing")
	if !errors.Is(err, label.ErrNotFound) {
		t.Fatalf("error: got %v, want ErrNotFound", err)
	}
}

func TestSupplyDocumentResults(t *testing.T) {
	t.Parallel()

	failure := errors.New("database failed")
	for _, system := range []string{"erp", "wb"} {
		for _, tc := range []struct {
			name  string
			cause error
			want  error
		}{
			{
				name: "stored",
			},
			{
				name:  "missing",
				cause: fmt.Errorf("query: %w", pgx.ErrNoRows),
				want:  label.ErrSupplyDocumentNotFound,
			},
			{
				name:  "failure",
				cause: failure,
				want:  failure,
			},
		} {
			t.Run(system+"/"+tc.name, func(t *testing.T) {
				t.Parallel()

				repo := mocks.NewMockRepository(gomock.NewController(t))
				service := label.MakeService(repo)
				fetch := service.GetSupplyDocumentByERP
				switch system {
				case "wb":
					repo.EXPECT().FetchSupplyDocumentByWB(gomock.Any(), "123").Return([]byte("PNG"), tc.cause)
					fetch = service.GetSupplyDocumentByWB
				default:
					repo.EXPECT().FetchSupplyDocumentByERP(gomock.Any(), "123").Return([]byte("PNG"), tc.cause)
				}

				content, err := fetch(t.Context(), "123")
				if !errors.Is(err, tc.want) {
					t.Fatalf("error = %v, want %v", err, tc.want)
				}

				if tc.want != nil {
					if content != nil {
						t.Fatal("error returned with content")
					}

					return
				}

				if string(content) != "PNG" {
					t.Fatalf("content = %q", content)
				}
			})
		}
	}
}
