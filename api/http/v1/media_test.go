package v1

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"efiro-api/internal/media"

	"github.com/uchaloop/httpx/problem"
)

func TestUploadProblemsMapToStatuses(t *testing.T) {
	t.Parallel()

	mapper, err := problem.MakeMapper(UploadProblemRules()...)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/v1/media/1/card", nil)

	broken := mapper.Map(request, errors.Join(media.ErrBrokenArchive, errors.New("zip: not a valid archive")))
	if broken.Status != http.StatusBadRequest || broken.Code != "broken_archive" {
		t.Fatalf("broken archive: %+v", broken)
	}

	// Причины по файлам доходят до клиента списком: карточка чинится за проход.
	invalid := mapper.Map(request, &media.InvalidUploadError{Problems: []media.ImageProblem{
		{Name: "2.jpg", Message: "image is 800x600, want 1200x1600"},
	}})
	if invalid.Status != http.StatusUnprocessableEntity || invalid.Code != "invalid_media_upload" {
		t.Fatalf("invalid upload: %+v", invalid)
	}

	if len(invalid.Errors) != 1 || invalid.Errors[0].Path != "2.jpg" {
		t.Fatalf("invalid upload errors: %+v", invalid.Errors)
	}
}
