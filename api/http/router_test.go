package http

import (
	"bufio"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
)

func makeTestRouter(h handlers, logger *slog.Logger, cfg Config) (http.Handler, error) {
	if cfg.CORSAllowOrigins == "" {
		origins, err := testCORSOrigins()
		if err != nil {
			return nil, err
		}
		cfg.CORSAllowOrigins = origins
	}
	return makeRouter(h, logger, cfg)
}

func testCORSOrigins() (string, error) {
	const key = "HTTP_CORS_ALLOW_ORIGINS"
	const fallback = "http://localhost:5173"

	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value, nil
	}

	file, err := os.Open("../../.env")
	if errors.Is(err, os.ErrNotExist) {
		return fallback, nil
	}
	if err != nil {
		return "", err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	origins := fallback
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		name, value, found := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !found || strings.TrimSpace(name) != key {
			continue
		}
		value, _, _ = strings.Cut(value, " #")
		origins = strings.Trim(strings.TrimSpace(value), "\"'")
		if origins == "" {
			origins = fallback
		}
	}
	return origins, scanner.Err()
}
