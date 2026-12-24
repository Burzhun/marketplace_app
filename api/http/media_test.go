package http

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"testing"

	"efiro-api/internal/media"

	"go.uber.org/mock/gomock"
)

const (
	mediaPath     = "/v1/media/1/650788159970/0"
	mediaCardPath = "/v1/media/1/650788159970"
	cacheForever  = "private, max-age=31536000, immutable"
)

var mediaKey = media.Key{Source: 1, OriginID: "650788159970", Position: 0}

// Тип ответа определяется по самим байтам, поэтому в тестах лежат настоящие
// сигнатуры форматов, а не слово "png".
var (
	pngContent  = []byte("\x89PNG\r\n\x1a\n" + "stored bytes")
	jpegContent = []byte("\xff\xd8\xff\xe0" + "stored bytes")
)

// storedFile - файл так, как его отдаёт сервис, и ETag, который из него должен
// получиться.
func storedFile() (media.File, string) {
	return storedContent(pngContent)
}

func storedContent(content []byte) (media.File, string) {
	checksum := sha256.Sum256(content)

	return media.File{Content: content, Checksum: checksum[:]}, `"` + hex.EncodeToString(checksum[:]) + `"`
}

func TestMediaServesPNG(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	file, etag := storedFile()
	test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(file, nil)

	test.api.Get(mediaPath).Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusOK).
		Header("Content-Type", "image/png").
		Header("Content-Disposition", "inline").
		Header("ETag", etag).
		Header("Cache-Control", "private, no-cache").
		Header("X-Content-Type-Options", "nosniff").
		BodyEqual(string(pngContent))
}

// Файл хранится в том формате, в котором его загрузили: JPEG не перекодируется
// и отдаётся как JPEG.
func TestMediaServesJPEG(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	file, etag := storedContent(jpegContent)
	test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(file, nil)

	test.api.Get(mediaPath).Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusOK).
		Header("Content-Type", "image/jpeg").
		Header("ETag", etag).
		BodyEqual(string(jpegContent))
}

func TestMediaDecodesEscapedOriginID(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	file, _ := storedFile()

	// В id карточек бывает '#': в URL он приходит как %23, а в сервис должен
	// попасть уже раскодированным.
	key := media.Key{Source: 1, OriginID: "1018222509537#6027215957508", Position: 2}
	test.files.EXPECT().Get(gomock.Any(), key).Return(file, nil)

	test.api.Get("/v1/media/1/1018222509537%236027215957508/2").Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusOK).
		BodyEqual(string(pngContent))
}

func TestMediaAnswersHeadWithHeadersOnly(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	file, etag := storedFile()
	test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(file, nil)

	// Тело HEAD клиент не получает никогда, поэтому проверяются заголовки: они
	// те же, что у GET, и длина - длина файла.
	test.api.Head(mediaPath).Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusOK).
		Header("Content-Type", "image/png").
		Header("Content-Length", strconv.Itoa(len(file.Content))).
		Header("ETag", etag).
		Header("Cache-Control", "private, no-cache")
}

func TestMediaAnswersNotModified(t *testing.T) {
	t.Parallel()

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()

			test := makeTransport(t)
			file, etag := storedFile()
			test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(file, nil)

			test.api.Request(method, mediaPath).Header("Authorization", "Bearer "+testLoginToken).Header("If-None-Match", etag).Context(test.ctx).Do().
				Status(http.StatusNotModified).
				Header("ETag", etag).
				Header("Cache-Control", "private, no-cache").
				BodyEqual("")
		})
	}
}

func TestMediaServesChangedFile(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	file, etag := storedFile()
	test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(file, nil)

	// Устаревший ETag не даёт 304: клиент получает файл заново.
	test.api.Get(mediaPath).Header("If-None-Match", `"stale"`).Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusOK).
		Header("ETag", etag).
		BodyEqual(string(pngContent))
}

func TestMediaMapsServiceErrors(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		cause    error
		status   int
		expected map[string]any
	}{
		{
			name: "not found", cause: media.ErrNotFound, status: http.StatusNotFound,
			expected: problemDocument(http.StatusNotFound, mediaPath, map[string]any{
				"code":   "media_file_not_found",
				"detail": "Media file was not found",
			}),
		},
		{
			name: "unexpected", cause: errors.New("fetch media file: connection reset"),
			status: http.StatusInternalServerError, expected: internalProblem(mediaPath),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			transport := makeTransport(t)
			transport.files.EXPECT().Get(gomock.Any(), mediaKey).Return(media.File{}, test.cause)

			// Ошибка не кэшируется на год: заголовки кэша есть только у файла.
			transport.api.Get(mediaPath).Header("Authorization", "Bearer "+testLoginToken).Context(transport.ctx).Do().
				Status(test.status).
				Header("Content-Type", problemJSON).
				HeaderAbsent("Cache-Control").
				HeaderAbsent("ETag").
				JSONEqual(test.expected)
		})
	}
}

func TestMediaAnswersHeadNotFoundWithHeadersOnly(t *testing.T) {
	t.Parallel()

	test := makeTransport(t)
	test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(media.File{}, media.ErrNotFound)

	test.api.Head(mediaPath).Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusNotFound).
		Header("Content-Type", problemJSON).
		HeaderAbsent("Cache-Control")
}

func TestMediaRejectsPathBeforeService(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		path    string
		status  int
		param   string
		code    string
		message string
	}{
		{
			name: "origin source is not a number", path: "/v1/media/ozon/650788159970/0",
			status: http.StatusBadRequest, param: "origin_source", code: "type", message: "origin_source must be an integer",
		},
		{
			name: "origin source is zero", path: "/v1/media/0/650788159970/0",
			status: http.StatusUnprocessableEntity, param: "origin_source", code: "min", message: "origin_source must be 1 or greater",
		},
		{
			name: "position is not a number", path: "/v1/media/1/650788159970/main",
			status: http.StatusBadRequest, param: "position", code: "type", message: "position must be an integer",
		},
		{
			name: "position is negative", path: "/v1/media/1/650788159970/-1",
			status: http.StatusUnprocessableEntity, param: "position", code: "min", message: "position must be 0 or greater",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// Ожиданий нет: разбор пути не должен доходить до сервиса.
			transport := makeTransport(t)

			transport.api.Get(test.path).Header("Authorization", "Bearer "+testLoginToken).Context(transport.ctx).Do().
				Status(test.status).
				Header("Content-Type", problemJSON).
				JSONEqual(invalidPathDocument(test.status, test.path, test.param, test.code, test.message))
		})
	}
}

func TestMediaFilenameURL(t *testing.T) {
	test := makeTransport(t)
	file, etag := storedContent(jpegContent)
	test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(file, nil)
	test.api.Get(mediaPath+"/image.jpg").Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusOK).
		Header("Content-Type", "image/jpeg").
		Header("ETag", etag).
		BodyEqual(string(jpegContent))
}

func TestMediaFilenameRejectsWrongExtension(t *testing.T) {
	test := makeTransport(t)
	file, _ := storedContent(jpegContent)
	test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(file, nil)
	test.api.Get(mediaPath+"/image.png").Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().Status(http.StatusNotFound)
}

func TestMediaVersionedFilenameURL(t *testing.T) {
	test := makeTransport(t)
	file, etag := storedContent(pngContent)
	test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(file, nil)
	test.api.Get(mediaPath+"/"+hex.EncodeToString(file.Checksum)+"/image.png").Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().
		Status(http.StatusOK).
		Header("ETag", etag).
		BodyEqual(string(pngContent))
}

func TestMediaVersionedFilenameRejectsChangedContent(t *testing.T) {
	test := makeTransport(t)
	file, _ := storedContent(pngContent)
	test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(file, nil)
	test.api.Get(mediaPath+"/old-checksum/image.png").Header("Authorization", "Bearer "+testLoginToken).Context(test.ctx).Do().Status(http.StatusNotFound)
}

func TestMediaCachePolicyByURL(t *testing.T) {
	t.Parallel()

	file, etag := storedFile()

	for _, suffix := range []string{"", "/image.png", "/" + hex.EncodeToString(file.Checksum) + "/image.png"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			for _, condition := range []string{"", etag, `"old"`} {
				t.Run(method+suffix+condition, func(t *testing.T) {
					t.Parallel()

					test := makeTransport(t)
					test.files.EXPECT().Get(gomock.Any(), mediaKey).Return(file, nil)

					policy := "private, no-cache"
					if suffix == "/"+hex.EncodeToString(file.Checksum)+"/image.png" {
						policy = cacheForever
					}

					status := http.StatusOK
					if condition == etag {
						status = http.StatusNotModified
					}

					test.api.Request(method, mediaPath+suffix).Header("Authorization", "Bearer "+testLoginToken).
						Header("If-None-Match", condition).Context(test.ctx).Do().
						Status(status).Header("ETag", etag).Header("Cache-Control", policy)
				})
			}
		}
	}
}
