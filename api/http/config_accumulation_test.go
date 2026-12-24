package http

import (
	"strings"
	"testing"
)

func TestConfigAccumulatesIndependentErrors(t *testing.T) {
	cfg := Config{
		TLSKeyFile:      "key.pem",
		RedirectAddress: ":8080",
	}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{"address is required", "must be set together", "redirect address requires"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %s: %v", want, err)
		}
	}
}
