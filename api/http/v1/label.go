//go:generate mockgen -source=label.go -destination=../../../internal/label/mocks/mock_service.go -package=mocks

package v1

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"strconv"

	"efiro-api/internal/label"

	"github.com/labstack/echo/v5"
	"github.com/uchaloop/echox"
	"github.com/uchaloop/httpx/problem"
)

type LabelService interface {
	GetOzonSupplyDocument(context.Context, string, string, bool) (label.OzonSupplyDocument, error)
	Get(ctx context.Context, source int, postingNumber string) ([]byte, error)
	GetSupplyDocumentByERP(ctx context.Context, id string) ([]byte, error)
	GetSupplyDocumentByWB(ctx context.Context, id string) ([]byte, error)
}

// LabelHandler отдаёт сохранённые этикетки Ozon и WB.
type LabelHandler struct {
	service LabelService
}

func MakeLabelHandler(service LabelService) *LabelHandler {
	return &LabelHandler{service: service}
}

// Get отвечает на GET /v1/label/{source}/{posting_number}. Нет этикетки -
// label.ErrNotFound, в 404 её превращает обработчик ошибок.
func (h *LabelHandler) Get(ctx *echo.Context) error {
	path, err := echox.BindPathAndValidate[struct {
		Source        int    `param:"source" validate:"oneof=1 2"`
		PostingNumber string `param:"posting_number" validate:"required"`
	}](ctx)
	if err != nil {
		return err
	}

	content, err := h.service.Get(ctx.Request().Context(), path.Source, path.PostingNumber)
	if err != nil {
		return err
	}

	contentType := "application/pdf"
	extension := ".pdf"

	if path.Source == 2 {
		contentType = http.DetectContentType(content)
		if contentType == "image/png" {
			extension = ".png"
		}
	}

	// FormatMediaType сам берёт имя файла в кавычки, если номер отправления
	// этого требует.
	disposition := mime.FormatMediaType("inline", map[string]string{"filename": path.PostingNumber + extension})
	ctx.Response().Header().Set("Content-Disposition", disposition)

	return ctx.Blob(http.StatusOK, contentType, content)
}

// GetSupplyDocumentByERP отдаёт сохранённый штрихкод по ID поставки ERP.
func (h *LabelHandler) GetSupplyDocumentByERP(ctx *echo.Context) error {
	return writeSupplyDocument(ctx, ctx.Param("erp_supply_id"), h.service.GetSupplyDocumentByERP)
}

// GetSupplyDocumentByWB отдаёт сохранённый штрихкод по ID поставки WB.
func (h *LabelHandler) GetSupplyDocumentByWB(ctx *echo.Context) error {
	return writeSupplyDocument(ctx, ctx.Param("wb_supply_id"), h.service.GetSupplyDocumentByWB)
}

func writeSupplyDocument(
	ctx *echo.Context,
	id string,
	fetch func(context.Context, string) ([]byte, error),
) error {
	content, err := fetch(ctx.Request().Context(), id)
	if err != nil {
		return err
	}

	ctx.Response().Header().Set(
		"Content-Disposition",
		mime.FormatMediaType("inline", map[string]string{"filename": id + ".png"}),
	)

	return ctx.Blob(http.StatusOK, "image/png", content)
}

// GetOzonSupplyDocument выдаёт общий PDF перевозки, не отдельную этикетку заказа.
func (h *LabelHandler) GetOzonSupplyDocument(ctx *echo.Context) error {
	return h.ozonSupplyDocument(ctx, true)
}

func (h *LabelHandler) GetOzonSupplyDocumentStatus(ctx *echo.Context) error {
	return h.ozonSupplyDocument(ctx, false)
}

func (h *LabelHandler) ozonSupplyDocument(ctx *echo.Context, isDownload bool) error {
	clientID := ctx.QueryParam("client_id")
	supplyID := ctx.Param("erp_supply_id")
	if len(clientID) == 0 || len(supplyID) == 0 {
		return problem.MakeError(problem.Template{
			Status: http.StatusBadRequest,
			Code:   "invalid_ozon_supply_document",
			Detail: "client_id and erp_supply_id are required",
		}, nil)
	}
	document, err := h.service.GetOzonSupplyDocument(ctx.Request().Context(), clientID, supplyID, isDownload)
	if err != nil {
		return err
	}

	ctx.Response().Header().Set("Cache-Control", "no-store")
	if !isDownload {
		return ctx.JSON(http.StatusOK, document)
	}

	if !document.IsReady {
		ctx.Response().Header().Set("Retry-After", "60")
		return ctx.JSON(http.StatusAccepted, document)
	}

	ctx.Response().Header().Set("X-Ozon-Carriage-Id", strconv.FormatInt(document.CarriageID, 10))
	ctx.Response().Header().Set("X-Document-Scope", "carriage")
	ctx.Response().Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{
		"filename": fmt.Sprintf("ozon-carriage-%d.pdf", document.CarriageID),
	}))

	return ctx.Blob(http.StatusOK, "application/pdf", document.Content)
}
