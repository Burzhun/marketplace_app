package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	v1 "efiro-api/api/http/v1"
	"efiro-api/internal/label"

	"github.com/uchaloop/httpx/apitest"
	"github.com/uchaloop/secret/v2"
	"go.uber.org/mock/gomock"
)

const labelPath = "/v1/label/1/41517061-0214-1"

type supplyDocumentService struct {
	v1.LabelService
	fetch func(string, string) ([]byte, error)
}

func (s supplyDocumentService) GetSupplyDocumentByERP(ctx context.Context, id string) ([]byte, error) {
	return s.fetch("erp", id)
}

func (s supplyDocumentService) GetSupplyDocumentByWB(ctx context.Context, id string) ([]byte, error) {
	return s.fetch("wb", id)
}

func TestLabelServesPDF(t *testing.T) {
	t.Parallel()

	// Ожидание с точными аргументами проверяет и то, что транспорт передал в
	// сервис: источник числом и номер отправления как есть.
	test := makeTransport(t)
	test.labels.EXPECT().Get(gomock.Any(), 1, "41517061-0214-1").Return([]byte("%PDF-1"), nil)

	test.api.Get(labelPath).Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusOK).
		Header("Content-Type", "application/pdf").
		Header("Content-Disposition", "inline; filename=41517061-0214-1.pdf").
		BodyEqual("%PDF-1")
}

func TestLabelQuotesFileNameWhenNeeded(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	test.labels.EXPECT().Get(gomock.Any(), 1, "41517061(1)").Return([]byte("%PDF-1"), nil)

	// Скобки - спецсимволы заголовка: без кавычек имя файла сломало бы
	// Content-Disposition.
	test.api.Get("/v1/label/1/41517061(1)").Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusOK).
		Header("Content-Disposition", `inline; filename="41517061(1).pdf"`)
}

func TestLabelMapsServiceErrors(t *testing.T) {
	t.Parallel()

	notFound := problemDocument(http.StatusNotFound, labelPath, map[string]any{
		"code":   "label_not_found",
		"detail": "Label was not found",
	})

	for _, test := range []struct {
		name     string
		cause    error
		status   int
		expected map[string]any
	}{
		{name: "ambiguous", cause: label.ErrAmbiguous, status: http.StatusConflict, expected: problemDocument(http.StatusConflict, labelPath, map[string]any{"code": "label_ambiguous", "detail": "Posting number belongs to multiple accounts"})},
		{name: "not found", cause: label.ErrNotFound, status: http.StatusNotFound, expected: notFound},
		{
			// Ошибку находит errors.Is, поэтому обёртка сервиса ей не мешает.
			name: "wrapped not found", cause: fmt.Errorf("fetch label: %w", label.ErrNotFound),
			status: http.StatusNotFound, expected: notFound,
		},
		{
			// JSONEqual не пропустит лишнее поле, так что причина не утечёт.
			name: "unexpected", cause: errors.New("dial tcp 10.0.0.5:5432: password authentication failed"),
			status: http.StatusInternalServerError, expected: internalProblem(labelPath),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			transport := makeTransport(t)
			transport.labels.EXPECT().Get(gomock.Any(), 1, "41517061-0214-1").Return(nil, test.cause)

			transport.api.Get(labelPath).Header("Authorization", "Bearer "+testLoginToken).Context(transport.ctx).Do().
				Status(test.status).
				Header("Content-Type", problemJSON).
				HeaderAbsent("Content-Disposition").
				JSONEqual(test.expected)
		})
	}
}

func TestLabelRejectsPathBeforeService(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		path    string
		status  int
		code    string
		message string
	}{
		{
			name:    "source is not a number",
			path:    "/v1/label/ozon/41517061-0214-1",
			status:  http.StatusBadRequest,
			code:    "type",
			message: "source must be an integer",
		},
		{
			name:    "source is not supported",
			path:    "/v1/label/3/41517061-0214-1",
			status:  http.StatusUnprocessableEntity,
			code:    "oneof",
			message: "source must be one of [1 2]",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// Ожиданий нет: разбор пути не должен доходить до сервиса.
			transport := makeTransport(t)

			transport.api.Get(test.path).Header("Authorization", "Bearer "+testLoginToken).Context(transport.ctx).Do().
				Status(test.status).
				Header("Content-Type", problemJSON).
				JSONEqual(invalidPathDocument(test.status, test.path, "source", test.code, test.message))
		})
	}
}

func TestLabelServesWB(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		content     []byte
		contentType string
		extension   string
	}{
		{
			name:        "PDF",
			content:     []byte("%PDF-1.7\nStored label"),
			contentType: "application/pdf",
			extension:   ".pdf",
		},
		{
			name:        "PNG",
			content:     []byte("\x89PNG\r\n\x1a\nStored label"),
			contentType: "image/png",
			extension:   ".png",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			transport := makeTransport(t)
			transport.labels.EXPECT().Get(gomock.Any(), 2, "123456789").Return(tc.content, nil)

			transport.api.Get("/v1/label/2/123456789").Header("Authorization", "Bearer "+testLoginToken).Context(transport.ctx).Do().
				Status(http.StatusOK).
				Header("Content-Type", tc.contentType).
				Header("Content-Disposition", "inline; filename=123456789"+tc.extension).
				BodyEqual(string(tc.content))
		})
	}
}

func TestLabelWBNotFound(t *testing.T) {
	t.Parallel()

	const path = "/v1/label/2/123456789"
	transport := makeTransport(t)
	transport.labels.EXPECT().Get(gomock.Any(), 2, "123456789").Return(nil, label.ErrNotFound)

	transport.api.Get(path).Header("Authorization", "Bearer "+testLoginToken).Context(transport.ctx).Do().
		Status(http.StatusNotFound).
		Header("Content-Type", problemJSON).
		HeaderAbsent("Content-Disposition").
		JSONEqual(problemDocument(http.StatusNotFound, path, map[string]any{
			"code":   "label_not_found",
			"detail": "Label was not found",
		}))
}

func TestSupplyDocumentRoutes(t *testing.T) {
	t.Parallel()

	for _, system := range []string{"erp", "wb"} {
		for _, tc := range []struct {
			name   string
			err    error
			status int
		}{
			{
				name:   "stored",
				status: http.StatusOK,
			},
			{
				name:   "not found",
				err:    fmt.Errorf("lookup: %w", label.ErrSupplyDocumentNotFound),
				status: http.StatusNotFound,
			},
			{
				name:   "database error",
				err:    errors.New("private database details"),
				status: http.StatusInternalServerError,
			},
		} {
			t.Run(system+"/"+tc.name, func(t *testing.T) {
				t.Parallel()

				const id = "supply(123)"
				const content = "\x89PNG\r\n\x1a\nStored supply barcode"
				called := false
				router, err := makeTestRouter(
					handlers{
						Label: v1.MakeLabelHandler(supplyDocumentService{
							fetch: func(gotSystem, gotID string) ([]byte, error) {
								called = true
								if gotSystem != system || gotID != id {
									t.Errorf("lookup = %s/%s, want %s/%s", gotSystem, gotID, system, id)
								}

								return []byte(content), tc.err
							},
						}),
					},
					slog.New(slog.DiscardHandler),
					Config{TokenSignatureKeys: secret.New(testLoginKey)},
				)
				if err != nil {
					t.Fatal(err)
				}

				path := "/v1/wb/supply/" + system + "/" + id + "/document"
				response := apitest.Make(t, router).Get(path).Header("Authorization", "Bearer "+testLoginToken).Do().Status(tc.status)
				switch tc.status {
				case http.StatusOK:
					response.Header("Content-Type", "image/png").
						Header("Content-Disposition", `inline; filename="supply(123).png"`).
						BodyEqual(content)
				case http.StatusNotFound:
					response.Header("Content-Type", problemJSON).
						HeaderAbsent("Content-Disposition").
						JSONEqual(problemDocument(
							http.StatusNotFound,
							path,
							map[string]any{
								"code":   "supply_document_not_found",
								"detail": "Supply document was not found",
							},
						))
				default:
					response.Header("Content-Type", problemJSON).
						HeaderAbsent("Content-Disposition").
						JSONEqual(internalProblem(path))
				}

				if !called {
					t.Error("document service was not called")
				}
			})
		}
	}
}

type ozonDocumentService struct {
	v1.LabelService
	fetch func(string, string, bool) (label.OzonSupplyDocument, error)
}

func (s ozonDocumentService) GetOzonSupplyDocument(_ context.Context, clientID, supplyID string, isContentIncluded bool) (label.OzonSupplyDocument, error) {
	return s.fetch(clientID, supplyID, isContentIncluded)
}

func TestOzonSupplyDocumentRoutes(t *testing.T) {
	for _, isStatus := range []bool{false, true} {
		for _, scenario := range []string{"ready", "pending", "missing", "error", "no_client"} {
			t.Run(fmt.Sprintf("%s/status=%t", scenario, isStatus), func(t *testing.T) {
				isCalled := false
				router, err := makeTestRouter(handlers{
					Label: v1.MakeLabelHandler(ozonDocumentService{
						fetch: func(clientID, supplyID string, isContentIncluded bool) (label.OzonSupplyDocument, error) {
							isCalled = true
							if clientID != "seller-a" || supplyID != "erp-123" || isContentIncluded == isStatus {
								t.Fatalf("unexpected lookup: %s %s content=%t", clientID, supplyID, isContentIncluded)
							}

							if scenario == "missing" {
								return label.OzonSupplyDocument{}, fmt.Errorf("lookup: %w", label.ErrSupplyDocumentNotFound)
							}
							if scenario == "error" {
								return label.OzonSupplyDocument{}, errors.New("private database details")
							}

							return label.OzonSupplyDocument{
								CarriageID:      99,
								State:           "confirmed",
								IsReady:         scenario == "ready",
								ContainersCount: 2,
								PostingNumbers:  []string{"a", "b"},
								Scope:           "carriage",
								Content:         []byte("%PDF-1.7\nprivate PDF"),
							}, nil
						},
					}),
				}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
				if err != nil {
					t.Fatal(err)
				}

				path := "/v1/ozon/supply/erp/erp-123/document"
				if isStatus {
					path += "/status"
				}
				url := path + "?client_id=seller-a"
				if scenario == "no_client" {
					url = path
				}

				response := apitest.Make(t, router).Get(url).Header("Authorization", "Bearer "+testLoginToken).Do()
				switch scenario {
				case "no_client":
					response.Status(http.StatusBadRequest)
					if isCalled {
						t.Fatal("invalid request reached service")
					}
				case "missing":
					response.Status(http.StatusNotFound).HeaderAbsent("Content-Disposition").JSONEqual(problemDocument(
						http.StatusNotFound,
						path,
						map[string]any{
							"code":   "supply_document_not_found",
							"detail": "Supply document was not found",
						},
					))
				case "error":
					response.Status(http.StatusInternalServerError).JSONEqual(internalProblem(path))
				default:
					response.Header("Cache-Control", "no-store")
					if scenario == "ready" && !isStatus {
						response.Status(http.StatusOK).
							Header("Content-Type", "application/pdf").
							Header("X-Ozon-Carriage-Id", "99").
							Header("X-Document-Scope", "carriage").
							Header("Content-Disposition", "inline; filename=ozon-carriage-99.pdf").
							BodyEqual("%PDF-1.7\nprivate PDF")
						return
					}

					if isStatus {
						response.Status(http.StatusOK).HeaderAbsent("Retry-After")
					} else {
						response.Status(http.StatusAccepted).Header("Retry-After", "60")
					}
					response.HeaderAbsent("Content-Disposition").JSONEqual(map[string]any{
						"carriageId":      99,
						"state":           "confirmed",
						"ready":           scenario == "ready",
						"containersCount": 2,
						"postingNumbers":  []string{"a", "b"},
						"scope":           "carriage",
					})
				}
			})
		}
	}
}
