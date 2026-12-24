package session

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

const testKey = "test-session-key-0123456789abcdef0123456789"

func TestSevenDayExpiry(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	token, expires, err := Issue(testKey, now)
	if err != nil {
		t.Fatal(err)
	}
	if expires != now.Add(7*24*time.Hour).Unix() {
		t.Fatal("incorrect lifetime")
	}
	for _, tc := range []struct {
		at    time.Time
		valid bool
	}{
		{now, true},
		{now.Add(Lifetime - time.Second), true},
		{now.Add(Lifetime), false},
		{now.Add(Lifetime + time.Second), false},
		{now.Add(-time.Second), false},
	} {
		if got := Valid(token, []string{testKey}, tc.at); got != tc.valid {
			t.Errorf("valid at %s = %v, want %v", tc.at, got, tc.valid)
		}
	}
}

func TestCannotExtendOrForgeSession(t *testing.T) {
	now := time.Now()
	token, _, err := Issue(testKey, now)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	parts[1] = base64.RawURLEncoding.EncodeToString([]byte(`{"iat":1,"exp":9999999999,"nonce":"forged"}`))
	for _, candidate := range []string{"", testKey, "v1.bad.bad", strings.Join(parts, "."), token + "x", strings.Repeat("a", 1025)} {
		if Valid(candidate, []string{testKey}, now) {
			t.Fatal("accepted an invalid token")
		}
	}
	if Valid(token, []string{"different-session-key"}, now) {
		t.Fatal("accepted wrong signing key")
	}
	if Valid(token, nil, now) {
		t.Fatal("accepted token without signing keys")
	}
	if !Valid(token, []string{"rotated-key", testKey}, now) {
		t.Fatal("rotation rejected active key")
	}
	other, _, err := Issue(testKey, now)
	if err != nil {
		t.Fatal(err)
	}
	if other == token {
		t.Fatal("separate logins must have distinct tokens")
	}
}
