//go:generate mockgen -source=media.go -destination=../../../internal/media/mocks/mock_service.go -package=mocks

package v1

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"

	"efiro-api/internal/media"

	"github.com/labstack/echo/v5"
	"github.com/uchaloop/echox"
	"github.com/uchaloop/httpx/problem"
)

type MediaService interface {
	Get(ctx context.Context, key media.Key) (media.File, error)
	Create(ctx context.Context, upload media.Upload) ([]media.Result, error)
	Delete(ctx context.Context, key media.CardKey) error
}

// MediaHandler отдаёт публичные изображения карточек.
type MediaHandler struct {
	service MediaService
}

func MakeMediaHandler(service MediaService) *MediaHandler {
	return &MediaHandler{service: service}
}

// Get отвечает на GET и HEAD /v1/media/{origin_source}/{origin_id}/{position}.
// URL без checksum перепроверяется по ETag; проверенный checksum позволяет
// долго кэшировать конкретное содержимое.
func (h *MediaHandler) Get(ctx *echo.Context) error {
	path, err := echox.BindPathAndValidate[struct {
		Source   int    `param:"origin_source" validate:"min=1"`
		OriginID string `param:"origin_id" validate:"required"`
		Position int    `param:"position" validate:"min=0"`
	}](ctx)
	if err != nil {
		return err
	}

	key := media.Key{Source: path.Source, OriginID: path.OriginID, Position: path.Position}

	file, err := h.service.Get(ctx.Request().Context(), key)
	if err != nil {
		return err
	}

	contentType := http.DetectContentType(file.Content)

	if filename := ctx.Param("filename"); len(filename) > 0 {
		expected := "image.png"
		if contentType == "image/jpeg" {
			expected = "image.jpg"
		}

		if filename != expected {
			return media.ErrNotFound
		}
	}

	if checksum := ctx.Param("checksum"); len(checksum) > 0 && checksum != hex.EncodeToString(file.Checksum) {
		return media.ErrNotFound
	}

	etag := `"` + hex.EncodeToString(file.Checksum) + `"`

	header := ctx.Response().Header()
	header.Set("Content-Disposition", "inline")
	header.Set("Cache-Control", "private, no-cache")
	if len(ctx.Param("checksum")) > 0 {
		header.Set("Cache-Control", "private, max-age=31536000, immutable")
	}
	header.Set("ETag", etag)
	header.Set("X-Content-Type-Options", "nosniff")

	if ctx.Request().Header.Get("If-None-Match") == etag {
		return ctx.NoContent(http.StatusNotModified)
	}

	// Тип берётся из самих байтов: файл хранится в том формате, в котором его
	// загрузили, - и JPEG, и PNG.
	if ctx.Request().Method == http.MethodHead {
		// Тело HEAD-ответа net/http отбросит сам, а длину не посчитает.
		header.Set("Content-Type", contentType)
		header.Set("Content-Length", strconv.Itoa(len(file.Content)))

		return ctx.NoContent(http.StatusOK)
	}

	return ctx.Blob(http.StatusOK, contentType, file.Content)
}

// Post создаёт изображения карточки из ZIP-архива. Токен проверяет middleware
// маршрута, до чтения тела.
func (h *MediaHandler) Post(ctx *echo.Context) error {
	if err := requireZip(ctx.Request()); err != nil {
		return err
	}

	path, err := echox.BindPathAndValidate[struct {
		Source   int    `param:"origin_source" validate:"min=1"`
		OriginID string `param:"origin_id" validate:"required"`
	}](ctx)
	if err != nil {
		return err
	}

	archive, err := io.ReadAll(ctx.Request().Body)
	if err != nil {
		return err
	}

	files, err := h.service.Create(
		ctx.Request().Context(),
		media.Upload{
			Source:   path.Source,
			OriginID: path.OriginID,
			Archive:  archive,
		})
	if err != nil {
		return err
	}

	return ctx.JSON(http.StatusCreated, makeUploadResponse(files))
}

// Delete удаляет все позиции указанной карточки. Повторный вызов возвращает 204.
func (h *MediaHandler) Delete(ctx *echo.Context) error {
	path, err := echox.BindPathAndValidate[struct {
		Source   int    `param:"origin_source" validate:"min=1"`
		OriginID string `param:"origin_id" validate:"required"`
	}](ctx)
	if err != nil {
		return err
	}

	if err := h.service.Delete(ctx.Request().Context(), media.CardKey{
		Source: path.Source, OriginID: path.OriginID,
	}); err != nil {
		return err
	}

	return ctx.NoContent(http.StatusNoContent)
}

// requireZip разбирает тип, а не сравнивает строку: клиенты дописывают к нему
// параметры вроде charset.
func requireZip(r *http.Request) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err == nil && (mediaType == zipMediaType || mediaType == "application/x-zip-compressed") {
		return nil
	}

	return problem.MakeError(problem.Template{
		Status: http.StatusUnsupportedMediaType,
		Detail: "Content-Type must be " + zipMediaType,
		Code:   "unsupported_media_type",
		Header: http.Header{"Accept": []string{zipMediaType}},
	}, nil)
}

const zipMediaType = "application/zip"

type uploadResponse struct {
	Files []uploadFile `json:"files"`
}

type uploadFile struct {
	Position int          `json:"position"`
	Path     string       `json:"path"`
	Bytes    int          `json:"bytes"`
	Status   media.Status `json:"status"`
	URL      string       `json:"url"`
}

func makeUploadResponse(results []media.Result) uploadResponse {
	files := make([]uploadFile, 0, len(results))
	for _, file := range results {
		files = append(files, uploadFile{
			Position: file.Key.Position,
			Path:     file.Path,
			Bytes:    file.Bytes,
			Status:   file.Status,
			URL:      "/v1/media/" + strconv.Itoa(file.Key.Source) + "/" + url.PathEscape(file.Key.OriginID) + "/" + strconv.Itoa(file.Key.Position),
		})
	}

	return uploadResponse{Files: files}
}

// UploadProblemRules keeps failures of the archive/domain boundary stable for
// callers while the detailed causes remain useful in server logs.
func UploadProblemRules() []problem.Rule {
	return []problem.Rule{
		problem.WhenIs(media.ErrBrokenArchive, problem.Template{
			Status: http.StatusBadRequest, Code: "broken_archive", Detail: "Archive is not a readable ZIP file",
		}),
		problem.When(func(err error) (problem.Template, bool) {
			var invalid *media.InvalidUploadError
			if !errors.As(err, &invalid) {
				return problem.Template{}, false
			}

			params := make([]problem.InvalidParam, 0, len(invalid.Problems))
			for _, item := range invalid.Problems {
				params = append(params, problem.InvalidParam{Path: item.Name, Message: item.Message})
			}

			return problem.Template{Status: http.StatusUnprocessableEntity, Code: "invalid_media_upload", Detail: "Archive images are invalid", Errors: params}, true
		}),
	}
}
