package v1

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"efiro-api/internal/ozoncard"

	"github.com/labstack/echo/v5"
	"github.com/shopspring/decimal"
	"github.com/uchaloop/httpx/problem"
)

type OzonCardService interface {
	QueuePrice(context.Context, string, decimal.Decimal) error
}

type OzonCardHandler struct {
	service OzonCardService
}

func MakeOzonCardHandler(service OzonCardService) *OzonCardHandler {
	return &OzonCardHandler{service: service}
}

func (h *OzonCardHandler) QueuePrice(ctx *echo.Context) error {
	var body struct {
		Cost decimal.Decimal `json:"cost"`
	}

	decoder := json.NewDecoder(ctx.Request().Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		return invalidCost(err)
	}

	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return invalidCost(err)
	}

	err := h.service.QueuePrice(ctx.Request().Context(), ctx.Param("offer_id"), body.Cost)
	switch {
	case errors.Is(err, ozoncard.ErrInvalidCost):
		return invalidCost(err)
	case errors.Is(err, ozoncard.ErrCardNotFound):
		return problem.MakeError(problem.Template{
			Status: http.StatusNotFound,
			Code:   "ozon_card_not_found",
			Detail: "Ozon card was not found",
		}, err)
	case errors.Is(err, ozoncard.ErrPriceBusy):
		return problem.MakeError(problem.Template{
			Status: http.StatusConflict,
			Code:   "ozon_price_busy",
			Detail: "Ozon price update is processing; retry after the lease expires",
		}, err)
	case err != nil:
		return err
	}

	return ctx.NoContent(http.StatusAccepted)
}

func invalidCost(err error) error {
	return problem.MakeError(problem.Template{
		Status: http.StatusBadRequest,
		Code:   "invalid_cost",
		Detail: "Provide a positive CNY cost with at most two decimal places within numeric(18,2)",
	}, err)
}
