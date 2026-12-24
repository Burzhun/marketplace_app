package v1

import (
	"context"
	"net/http"

	"efiro-api/internal/store"

	"github.com/labstack/echo/v5"
)

type StoreService interface {
	GetAll(context.Context) (store.Stores, error)
}

var _ StoreService = (*store.Service)(nil)

type StoreHandler struct {
	service StoreService
}

func MakeStoreHandler(service StoreService) *StoreHandler {
	return &StoreHandler{service: service}
}

func (h *StoreHandler) GetAll(ctx *echo.Context) error {
	stores, err := h.service.GetAll(ctx.Request().Context())
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, stores)
}
