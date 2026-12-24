package v1

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"efiro-api/internal/card1688"

	"github.com/labstack/echo/v5"
	"github.com/uchaloop/httpx/problem"
)

type Card1688Service interface {
	Get(context.Context, []int64, *int64) (card1688.Cards, error)
	GetAll(context.Context, int) (card1688.Cards, error)
	GetByID(context.Context, string) (card1688.Card, error)
}

type Card1688Handler struct {
	service Card1688Service
}

func MakeCard1688Handler(service Card1688Service) *Card1688Handler {
	return &Card1688Handler{service: service}
}

func (h *Card1688Handler) GetCard(ctx *echo.Context) error {
	var skuID *int64
	if values, present := ctx.QueryParams()["sku_id"]; present {
		if len(values) != 1 {
			return invalidSKUID()
		}

		id, err := strconv.ParseInt(strings.TrimSpace(values[0]), 10, 64)
		if err != nil || id <= 0 {
			return invalidSKUID()
		}

		skuID = &id
	}

	return h.getCards(ctx, []string{ctx.Param("offer_id")}, skuID)
}

func (h *Card1688Handler) GetCards(ctx *echo.Context) error {
	if values, present := ctx.QueryParams()["id"]; present {
		if len(values) != 1 || len(ctx.QueryParams()["offer_ids"]) != 0 {
			return invalidCardID()
		}
		id := strings.TrimSpace(values[0])
		if id == "" {
			return invalidCardID()
		}
		card, err := h.service.GetByID(ctx.Request().Context(), id)
		if errors.Is(err, card1688.ErrCardNotFound) {
			return problem.MakeError(problem.Template{
				Status: http.StatusNotFound,
				Code:   "card_not_found",
				Detail: "Card was not found",
			}, err)
		}
		if err != nil {
			return err
		}
		return ctx.JSON(http.StatusOK, card)
	}
	return h.getCards(ctx, ctx.QueryParams()["offer_ids"], nil)
}

func invalidCardID() error {
	return problem.MakeError(problem.Template{
		Status: http.StatusBadRequest,
		Code:   "invalid_card_id",
		Detail: "Provide a single non-empty card id without offer_ids",
	}, card1688.ErrInvalidCardID)
}

func (h *Card1688Handler) getCards(ctx *echo.Context, values []string, skuID *int64) error {
	if len(values) == 0 {
		page := 1
		err := echo.QueryParamsBinder(ctx).
			Int("page", &page).
			BindError()

		if err != nil || page < 1 {
			return ctx.String(http.StatusBadRequest, "invalid page number")
		}

		cards, err := h.service.GetAll(ctx.Request().Context(), page)
		if err != nil {
			return err
		}

		return ctx.JSON(http.StatusOK, cards)
	}

	if len(values) > card1688.MaxOfferIDs {
		return invalidOfferIDs()
	}

	offerIDs := make([]int64, 0, len(values))
	for _, value := range values {
		id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil || id <= 0 {
			return invalidOfferIDs()
		}

		offerIDs = append(offerIDs, id)
	}

	cards, err := h.service.Get(ctx.Request().Context(), offerIDs, skuID)
	if err != nil {
		return err
	}

	return ctx.JSON(http.StatusOK, cards)
}

func invalidOfferIDs() error {
	return problem.MakeError(problem.Template{
		Status: http.StatusBadRequest,
		Code:   "invalid_offer_ids",
		Detail: "Provide 1 to 100 positive integer offer IDs; repeat offer_ids for a list",
	}, card1688.ErrInvalidOfferIDs)
}

func invalidSKUID() error {
	return problem.MakeError(problem.Template{
		Status: http.StatusBadRequest,
		Code:   "invalid_sku_id",
		Detail: "Provide a single positive integer sku_id",
	}, nil)
}
