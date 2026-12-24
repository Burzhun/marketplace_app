package v1

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"efiro-api/internal/order"

	"github.com/labstack/echo/v5"
)

type OrderService interface {
	GetAll(context.Context, int, order.Filter) (order.Orders, error)
	GetOrderStats(context.Context) (order.OrderStats, error)
}

var _ OrderService = (*order.Service)(nil)

type OrderHandler struct {
	service OrderService
}

func MakeOrderHandler(service OrderService) *OrderHandler {
	return &OrderHandler{service: service}
}

func (h *OrderHandler) GetAll(ctx *echo.Context) error {
	page := 1
	err := echo.QueryParamsBinder(ctx).
		Int("page", &page).
		BindError()

	if err != nil || page < 1 {
		return ctx.String(http.StatusBadRequest, "invalid page number")
	}
	filter := order.Filter{}
	if id:=ctx.QueryParam("id");id!=""{
		intId, err := strconv.ParseUint(id, 10, 63)
		if err != nil {
			return ctx.String(http.StatusBadRequest, "Некорректный id")
		}
		filter.Id = intId
	}
	if typeField:=ctx.QueryParam("type");typeField!=""{
		switch typeField {
			case "OZ", "WB":
			default:
				return ctx.String(http.StatusBadRequest, "Некорректный тип")
		}
		filter.Type = typeField
	}
	if status:=ctx.QueryParam("status");status!=""{
		switch status {
			case "cancelled","delivering", "delivered","awaiting_deliver","no_status":
			default:
				return ctx.String(http.StatusBadRequest, "Некорректный статус")
		}
		filter.Status = status
	}
	if dateFrom:=ctx.QueryParam("date_from");dateFrom!=""{
		parsed, err := time.Parse(time.DateOnly, dateFrom);
		if  err != nil || parsed.Year() < 1 {
			return ctx.String(http.StatusBadRequest, "invalid date, expected YYYY-MM-DD")
		}
		filter.DateFrom = parsed
	}
	if dateTo:=ctx.QueryParam("date_to");dateTo!=""{
		parsed, err := time.Parse(time.DateOnly, dateTo);
		if  err != nil || parsed.Year() < 1 {
			return ctx.String(http.StatusBadRequest, "invalid date, expected YYYY-MM-DD")
		}
		filter.DateTo = parsed
	}
	if !filter.DateTo.IsZero() && filter.DateFrom.After(filter.DateTo) {
		return ctx.String(http.StatusBadRequest, "date_from must not be after date_to")
	}

	orders, err := h.service.GetAll(ctx.Request().Context(), page, filter)
	if err != nil {
		return err
	}

	return ctx.JSON(http.StatusOK, orders)
}

func (h *OrderHandler) GetOrderStats(ctx *echo.Context) error {
	stats, err := h.service.GetOrderStats(ctx.Request().Context())
	if err != nil {
		return err
	}

	return ctx.JSON(http.StatusOK, stats)
}
