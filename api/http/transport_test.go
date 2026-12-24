package http

import (
	"context"
	"efiro-api/internal/card1688"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	v1 "efiro-api/api/http/v1"
	"efiro-api/docs"
	labelmocks "efiro-api/internal/label/mocks"
	"efiro-api/internal/media"
	mediamocks "efiro-api/internal/media/mocks"

	"github.com/uchaloop/httpx/apitest"
	"github.com/uchaloop/secret/v2"
	"go.uber.org/mock/gomock"
)

// transport - HTTP-контракт поверх production-сборки: echox.Make, правила
// ошибок и таблица маршрутов те же, что в сервисе, подменены только сервисы.
// Обработчик работает в горутине сервера, поэтому gomock отменяет ctx при
// неожиданном вызове: запрос завершается сообщением gomock, а не зависает.
type transport struct {
	api    *apitest.Test
	router http.Handler
	ctx    context.Context
	labels *labelmocks.MockLabelService
	files  *mediamocks.MockMediaService
}

const testMediaWriteToken = "0123456789abcdef0123456789abcdef"

func makeTransport(t *testing.T) transport {
	return makeTransportWithTokens(t, testMediaWriteToken)
}

func makeTransportWithTokens(t *testing.T, tokens string) transport {
	t.Helper()

	controller, ctx := gomock.WithContext(t.Context(), t)
	labels := labelmocks.NewMockLabelService(controller)
	files := mediamocks.NewMockMediaService(controller)

	router, err := makeTestRouter(handlers{
		Label: v1.MakeLabelHandler(labels),
		Media: v1.MakeMediaHandler(files),
	}, slog.New(slog.DiscardHandler), Config{MediaWriteTokens: secret.New(tokens), TokenSignatureKeys: secret.New(testLoginKey)})
	if err != nil {
		t.Fatal(err)
	}

	return transport{
		api:    apitest.Make(t, router),
		router: router,
		ctx:    ctx,
		labels: labels,
		files:  files,
	}
}

// Ожидаемые документы - литералы, независимые от production-типов: сменившийся
// код или текст роняет тест, а не меняет обе стороны сразу.

const problemJSON = "application/problem+json"

func problemDocument(status int, instance string, members map[string]any) map[string]any {
	document := map[string]any{
		"type":     "about:blank",
		"title":    http.StatusText(status),
		"status":   status,
		"instance": instance,
	}

	maps.Copy(document, members)

	return document
}

// internalProblem - всё, что клиент видит при непредвиденной ошибке.
func internalProblem(instance string) map[string]any {
	return problemDocument(http.StatusInternalServerError, instance, map[string]any{"code": "internal_error"})
}

// invalidPathDocument - ответ на значение пути, которое не разобралось (400) или
// нарушает ограничение (422).
func invalidPathDocument(status int, instance, path, code, message string) map[string]any {
	detail := "Request parameters are invalid"
	if status == http.StatusBadRequest {
		detail = "Request parameters could not be decoded"
	}

	return problemDocument(status, instance, map[string]any{
		"code":   "invalid_request",
		"detail": detail,
		"errors": []map[string]any{{"path": path, "code": code, "message": message}},
	})
}

func TestRouterServesConventionalResponses(t *testing.T) {
	t.Parallel()

	// Ожиданий нет: ни один из этих запросов не должен дойти до сервисов.
	test := makeTransport(t)

	test.api.Get("/ping").Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusNoContent).
		BodyEqual("")

	test.api.Get("/docs/v1/openapi.yaml").Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusOK).
		Header("Content-Type", "application/yaml").
		BodyEqual(string(docs.V1OpenAPI))

	test.api.Get("/v2/label/1/41517061-0214-1").Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusNotFound).
		Header("Content-Type", problemJSON).
		JSONEqual(problemDocument(http.StatusNotFound, "/v2/label/1/41517061-0214-1", nil))
}

func TestRouterRejectsUnsupportedMethods(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)

	for _, request := range []struct {
		method string
		path   string
		allow  string
	}{
		{
			method: http.MethodPost,
			path:   labelPath,
			allow:  "OPTIONS, GET",
		},
		{
			method: http.MethodDelete,
			path:   mediaPath,
			allow:  "OPTIONS, GET, HEAD",
		},
		{
			method: http.MethodPut,
			path:   mediaCardPath,
			allow:  "OPTIONS, DELETE, POST",
		},
	} {
		test.api.Request(request.method, request.path).Context(test.ctx).Do().
			Status(http.StatusMethodNotAllowed).
			Header("Allow", request.allow).
			Header("Content-Type", problemJSON).
			JSONEqual(problemDocument(http.StatusMethodNotAllowed, request.path, nil))
	}
}

func TestRouterRejectsMediaUploadWithoutBearer(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	test.api.Post("/v1/media/1/650788159970").Header("Content-Type", "application/zip").Context(test.ctx).Do().
		Status(http.StatusUnauthorized).
		Header("WWW-Authenticate", `Bearer realm="media-write"`).
		Header("Content-Type", problemJSON).
		JSONEqual(problemDocument(http.StatusUnauthorized, "/v1/media/1/650788159970", map[string]any{
			"code": "invalid_media_write_token", "detail": "A valid media write bearer token is required",
		}))
}

func TestDeleteMediaRequiresBearer(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	const path = "/v1/media/1/card"
	test.api.Delete(path).Context(test.ctx).Do().
		Status(http.StatusUnauthorized).
		JSONEqual(problemDocument(http.StatusUnauthorized, path, map[string]any{
			"code": "invalid_media_write_token", "detail": "A valid media write bearer token is required",
		}))
}

func TestDeleteMediaRejectsInvalidBearer(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	const path = "/v1/media/1/card"
	test.api.Delete(path).Header("Authorization", "Bearer wrong-token").Context(test.ctx).Do().
		Status(http.StatusUnauthorized)
}

func TestDeleteMediaAllowsIndependentBearerTokens(t *testing.T) {
	t.Parallel()

	const secondToken = "fedcba9876543210fedcba9876543210"
	test := makeTransportWithTokens(t, testMediaWriteToken+","+secondToken)
	test.files.EXPECT().Delete(gomock.Any(), media.CardKey{
		Source:   1,
		OriginID: "card",
	}).Return(nil)
	test.api.Delete("/v1/media/1/card").Header("Authorization", "Bearer "+secondToken).Context(test.ctx).Do().
		Status(http.StatusNoContent)
}

func TestDeleteMediaRejectsRevokedBearer(t *testing.T) {
	t.Parallel()

	test := makeTransportWithTokens(t, testMediaWriteToken)
	test.api.Delete("/v1/media/1/card").Header("Authorization", "Bearer fedcba9876543210fedcba9876543210").Context(test.ctx).Do().
		Status(http.StatusUnauthorized)
}

func TestPostMediaAcceptsBearerOnMainRouter(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	test.files.EXPECT().Create(gomock.Any(), media.Upload{
		Source:   1,
		OriginID: "card",
		Archive:  []byte("not a ZIP"),
	}).Return(nil, media.ErrBrokenArchive)

	request := httptest.NewRequest(http.MethodPost, "/v1/media/1/card", strings.NewReader("not a ZIP"))
	request.Header.Set("Authorization", "Bearer "+testMediaWriteToken)
	request.Header.Set("Content-Type", "application/zip")
	recorder := httptest.NewRecorder()
	test.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("POST response: status %d, body %q", recorder.Code, recorder.Body.String())
	}
}

func TestDeleteMediaRemovesCardWithBearer(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	test.files.EXPECT().Delete(gomock.Any(), media.CardKey{
		Source:   1,
		OriginID: "card#1",
	}).Return(nil)

	request := httptest.NewRequest(http.MethodDelete, "/v1/media/1/card%231", nil)
	request.Header.Set("Authorization", "Bearer "+testMediaWriteToken)
	recorder := httptest.NewRecorder()
	test.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent || recorder.Body.Len() != 0 {
		t.Fatalf("DELETE response: status %d, body %q", recorder.Code, recorder.Body.String())
	}
}

func TestRouterRecoversPanic(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	test.labels.EXPECT().Get(gomock.Any(), 1, "41517061-0214-1").DoAndReturn(
		func(context.Context, int, string) ([]byte, error) { panic("label storage exploded") },
	)

	// Паника становится безопасной 500: ни её текст, ни стек до клиента не доходят.
	test.api.Get(labelPath).Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusInternalServerError).
		Header("Content-Type", problemJSON).
		JSONEqual(internalProblem(labelPath))
}

type card1688ContractService struct {
	cardID  string
	card    card1688.Card
	cardErr error
	cards   card1688.Cards
	asked   []int64
	skuID   *int64
}

func (s *card1688ContractService) Get(_ context.Context, ids []int64, skuID *int64) (card1688.Cards, error) {
	s.asked = ids
	s.skuID = skuID
	return s.cards, nil
}

func (s *card1688ContractService) GetAll(_ context.Context, _ int) (card1688.Cards, error) {
	return s.cards, nil
}

func (s *card1688ContractService) GetByID(_ context.Context, id string) (card1688.Card, error) {
	s.cardID = id
	return s.card, s.cardErr
}

func TestCard1688IDFilter(t *testing.T) {
	for _, query := range []string{"?id=550e8400-e29b-41d4-a716-446655440000", "?id=9223372036854775806", "?id=", "?id=%20", "?id=1&id=2", "?id=1&offer_ids=2"} {
		t.Run(query, func(t *testing.T) {
			service := &card1688ContractService{card: card1688.Card{
				ID:    pgtype.Text{String: strings.TrimPrefix(query, "?id="), Valid: true},
				Title: "Product",
			}}
			router, err := makeTestRouter(handlers{Card1688: v1.MakeCard1688Handler(service)}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
			if err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, authenticatedGET("/v1/1688/card"+query))
			if query == "?id=550e8400-e29b-41d4-a716-446655440000" || query == "?id=9223372036854775806" {
				if recorder.Code != http.StatusOK || service.cardID != strings.TrimPrefix(query, "?id=") {
					t.Fatalf("status=%d id=%s body=%s", recorder.Code, service.cardID, recorder.Body.String())
				}
				var body map[string]json.RawMessage
				if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if string(body["id"]) != `"`+service.cardID+`"` || string(body["title"]) != `"Product"` || body["data"] != nil {
					t.Fatalf("expected a single unwrapped card: %s", recorder.Body.String())
				}
			} else if recorder.Code != http.StatusBadRequest || service.cardID != "" || !strings.Contains(recorder.Body.String(), "invalid_card_id") {
				t.Fatalf("status=%d id=%s body=%s", recorder.Code, service.cardID, recorder.Body.String())
			}
		})
	}
}

func TestCard1688IDErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{name: "not found", err: card1688.ErrCardNotFound, status: http.StatusNotFound, code: "card_not_found"},
		{name: "wrapped not found", err: errors.Join(errors.New("lookup"), card1688.ErrCardNotFound), status: http.StatusNotFound, code: "card_not_found"},
		{name: "database error", err: errors.New("database unavailable"), status: http.StatusInternalServerError, code: "internal_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &card1688ContractService{cardErr: tc.err}
			router, err := makeTestRouter(handlers{Card1688: v1.MakeCard1688Handler(service)}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
			if err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, authenticatedGET("/v1/1688/card?id=missing"))
			var body struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != tc.status || body.Code != tc.code || service.cardID != "missing" {
				t.Fatalf("status=%d body=%s; want status=%d code=%s", recorder.Code, recorder.Body.String(), tc.status, tc.code)
			}
		})
	}
}

func TestCard1688UnifiedAttributesWithoutInternalTimestamps(t *testing.T) {
	service := &card1688ContractService{
		cards: card1688.Cards{
			Data: []card1688.Card{
				{
					OfferID: 10,
					SKUID: pgtype.Int8{
						Int64: 101,
						Valid: true,
					},
					Title: "Синяя колонка",
					Image: pgtype.Text{
						String: "https://example.test/blue.jpg",
						Valid:  true,
					},
					DescriptionImages: []string{"https://example.test/description.jpg"},
					Attributes:        json.RawMessage(`[{"name":"Цвет","values":["Синий"]},{"name":"Материал","values":["Металл"]}]`),
				},
				{
					OfferID: 10,
					SKUID: pgtype.Int8{
						Int64: 102,
						Valid: true,
					},
					Title:      "Красная колонка",
					Attributes: json.RawMessage(`[{"name":"Цвет","values":["Красный"]}]`),
				},
				{
					OfferID: 20,
				},
			},
		},
	}
	for _, path := range []string{"/v1/1688/card/10", "/v1/1688/card?offer_ids=10"} {
		t.Run(path, func(t *testing.T) {
			router, err := makeTestRouter(handlers{
				Card1688: v1.MakeCard1688Handler(service),
			}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
			if err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, authenticatedGET(path))
			if recorder.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
			}
			if !reflect.DeepEqual(service.asked, []int64{10}) {
				t.Fatalf("ids=%v", service.asked)
			}
			var result struct {
				Data []map[string]json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Data) != 3 {
				t.Fatalf("data=%v", result.Data)
			}
			for i, row := range result.Data {
				for _, field := range []string{"images", "sku_images", "sku_attributes", "queried_at", "created_at", "updated_at"} {
					if _, ok := row[field]; ok {
						t.Fatalf("unexpected field %s in JSON response", field)
					}
				}
				expectedImage, err := json.Marshal(service.cards.Data[i].Image)
				if err != nil {
					t.Fatal(err)
				}

				if string(row["image"]) != string(expectedImage) {
					t.Fatalf("image=%s want=%s", row["image"], expectedImage)
				}

				var images []string
				if err := json.Unmarshal(row["description_images"], &images); err != nil {
					t.Fatal(err)
				}

				if !reflect.DeepEqual(images, service.cards.Data[i].DescriptionImages) {
					t.Fatalf("description images=%v", images)
				}

			}
			var attrs []struct {
				Name   string   `json:"name"`
				Values []string `json:"values"`
			}
			if err := json.Unmarshal(result.Data[0]["attributes"], &attrs); err != nil {
				t.Fatal(err)
			}
			if len(attrs) != 2 || attrs[0].Name != "Цвет" || !reflect.DeepEqual(attrs[0].Values, []string{"Синий"}) || attrs[1].Name != "Материал" {
				t.Fatalf("attributes=%v", attrs)
			}
			if string(result.Data[2]["attributes"]) != "null" || string(result.Data[2]["sku_id"]) != "null" {
				t.Fatalf("nullable fields=%v", result.Data[2])
			}
		})
	}
}

func TestCard1688LookupResponses(t *testing.T) {
	cases := []struct {
		name     string
		id       int64
		pathID   string
		cards    []card1688.Card
		wantSKUs []string
	}{
		{
			name:   "all SKU of one offer",
			id:     10,
			pathID: "10",
			cards: []card1688.Card{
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
			wantSKUs: []string{"101", "102"},
		},
		{
			name:     "offer without SKU",
			id:       20,
			pathID:   "20",
			cards:    []card1688.Card{{OfferID: 20}},
			wantSKUs: []string{"null"},
		},
		{
			name:   "unknown offer",
			id:     999,
			pathID: "999",
			cards:  []card1688.Card{},
		},
	}
	for _, tc := range cases {
		for _, path := range []string{"/v1/1688/card/" + tc.pathID, "/v1/1688/card?offer_ids=" + tc.pathID} {
			t.Run(tc.name+path, func(t *testing.T) {
				service := &card1688ContractService{cards: card1688.Cards{Data: tc.cards}}
				router, err := makeTestRouter(handlers{Card1688: v1.MakeCard1688Handler(service)}, slog.New(slog.DiscardHandler), Config{TokenSignatureKeys: secret.New(testLoginKey)})
				if err != nil {
					t.Fatal(err)
				}

				recorder := httptest.NewRecorder()
				router.ServeHTTP(recorder, authenticatedGET(path))
				if recorder.Code != http.StatusOK {
					t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				if !reflect.DeepEqual(service.asked, []int64{tc.id}) {
					t.Fatalf("requested IDs=%v", service.asked)
				}
				var result struct {
					Data []struct {
						OfferID int64           `json:"offer_id"`
						SKUID   json.RawMessage `json:"sku_id"`
					} `json:"data"`
				}
				if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if result.Data == nil || len(result.Data) != len(tc.wantSKUs) {
					t.Fatalf("data=%s", recorder.Body.String())
				}
				for i, row := range result.Data {
					if row.OfferID != tc.id || string(row.SKUID) != tc.wantSKUs[i] {
						t.Fatalf("row %d=%+v", i, row)
					}
				}
			})
		}
	}
}

func TestCard1688SKUFilter(t *testing.T) {
	for _, query := range []string{
		"",
		"?sku_id=20",
		"?sku_id=",
		"?sku_id=0",
		"?sku_id=-1",
		"?sku_id=abc",
		"?sku_id=9223372036854775808",
		"?sku_id=20&sku_id=21",
	} {
		t.Run(query, func(t *testing.T) {
			service := &card1688ContractService{cards: card1688.Cards{Data: []card1688.Card{}}}
			router, err := makeTestRouter(
				handlers{Card1688: v1.MakeCard1688Handler(service)},
				slog.New(slog.DiscardHandler),
				Config{TokenSignatureKeys: secret.New(testLoginKey)},
			)
			if err != nil {
				t.Fatal(err)
			}

			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedGET("/v1/1688/card/10"+query))

			want := http.StatusBadRequest
			if len(query) == 0 || query == "?sku_id=20" {
				want = http.StatusOK
			}

			if response.Code != want {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}

			if query == "?sku_id=20" && (service.skuID == nil || *service.skuID != 20) {
				t.Fatal("SKU не передан в сервис")
			}

			if len(query) == 0 && service.skuID != nil {
				t.Fatal("задан лишний фильтр SKU")
			}

			if want == http.StatusBadRequest && len(service.asked) > 0 {
				t.Fatal("некорректный SKU передан в сервис")
			}
		})
	}
}
