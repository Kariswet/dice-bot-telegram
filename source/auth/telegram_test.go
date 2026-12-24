package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestValidateTelegramInitData(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	raw := signedInitData("test-token", now, `{"id":123,"first_name":"Ari"}`)
	validator := NewTelegramInitDataValidator("test-token", time.Hour)
	validator.now = func() time.Time { return now }
	user, err := validator.Validate(raw)
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != 123 || user.FirstName != "Ari" {
		t.Fatalf("Validate() user = %+v", user)
	}
}

func TestRejectInvalidOrExpiredTelegramInitData(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	validator := NewTelegramInitDataValidator("test-token", time.Hour)
	validator.now = func() time.Time { return now }
	tests := map[string]string{
		"tampered": signedInitData("test-token", now, `{"id":123,"first_name":"Ari"}`) + "&user=%7B%22id%22%3A999%7D",
		"expired":  signedInitData("test-token", now.Add(-2*time.Hour), `{"id":123,"first_name":"Ari"}`),
		"no user":  signedInitData("test-token", now, "{}"),
		"no hash":  "auth_date=1800000000&user=%7B%22id%22%3A123%7D",
	}
	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := validator.Validate(raw); err == nil {
				t.Fatal("Validate() accepted invalid data")
			}
		})
	}
}

func signedInitData(token string, issuedAt time.Time, user string) string {
	values := url.Values{
		"auth_date": {strconv.FormatInt(issuedAt.Unix(), 10)},
		"query_id":  {"AAEAAAE"},
		"user":      {user},
	}
	keys := []string{"auth_date", "query_id", "user"}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+values.Get(key))
	}
	secretMAC := hmac.New(sha256.New, []byte(token))
	_, _ = secretMAC.Write([]byte("WebAppData"))
	dataMAC := hmac.New(sha256.New, secretMAC.Sum(nil))
	_, _ = dataMAC.Write([]byte(strings.Join(parts, "\n")))
	values.Set("hash", hex.EncodeToString(dataMAC.Sum(nil)))
	return values.Encode()
}
