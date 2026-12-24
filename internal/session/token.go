package session

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

const Lifetime = 7 * 24 * time.Hour

type claims struct {
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	Nonce     string `json:"nonce"`
}

func Issue(key string, now time.Time) (string, int64, error) {
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return "", 0, err
	}
	data := claims{
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(Lifetime).Unix(),
		Nonce:     base64.RawURLEncoding.EncodeToString(nonce),
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return "", 0, err
	}
	message := "v1." + base64.RawURLEncoding.EncodeToString(payload)
	return message + "." + sign(message, key), data.ExpiresAt, nil
}

func Valid(token string, keys []string, now time.Time) bool {
	if len(token) > 1024 || len(keys) == 0 {
		return false
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(signature) != sha256.Size {
		return false
	}
	message := parts[0] + "." + parts[1]
	matched := false
	for _, key := range keys {
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(message))
		if hmac.Equal(signature, mac.Sum(nil)) {
			matched = true
		}
	}
	if !matched {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var data claims
	if json.Unmarshal(payload, &data) != nil {
		return false
	}
	nonce, err := base64.RawURLEncoding.DecodeString(data.Nonce)
	return err == nil && len(nonce) == 32 &&
		data.IssuedAt > 0 && data.IssuedAt <= now.Unix() &&
		data.ExpiresAt > now.Unix() &&
		data.ExpiresAt-data.IssuedAt == int64(Lifetime/time.Second)
}

func sign(message, key string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(message))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
