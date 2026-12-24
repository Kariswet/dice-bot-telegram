package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidInitData = errors.New("invalid Telegram Mini App init data")

type TelegramUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	Username  string `json:"username,omitempty"`
}

type TelegramInitDataValidator struct {
	botToken string
	maxAge   time.Duration
	now      func() time.Time
}

func NewTelegramInitDataValidator(botToken string, maxAge time.Duration) *TelegramInitDataValidator {
	if maxAge <= 0 {
		maxAge = 24 * time.Hour
	}
	return &TelegramInitDataValidator{botToken: botToken, maxAge: maxAge, now: time.Now}
}

func (v *TelegramInitDataValidator) Validate(raw string) (TelegramUser, error) {
	if strings.TrimSpace(raw) == "" || len(raw) > 16*1024 || v.botToken == "" {
		return TelegramUser{}, ErrInvalidInitData
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return TelegramUser{}, ErrInvalidInitData
	}
	for _, entries := range values {
		if len(entries) != 1 {
			return TelegramUser{}, ErrInvalidInitData
		}
	}
	providedHash := values.Get("hash")
	if len(providedHash) != sha256.Size*2 {
		return TelegramUser{}, ErrInvalidInitData
	}
	if _, err := hex.DecodeString(providedHash); err != nil {
		return TelegramUser{}, ErrInvalidInitData
	}

	keys := make([]string, 0, len(values)-1)
	for key := range values {
		if key != "hash" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		lines = append(lines, key+"="+values.Get(key))
	}
	checkString := strings.Join(lines, "\n")

	secretMAC := hmac.New(sha256.New, []byte(v.botToken))
	_, _ = secretMAC.Write([]byte("WebAppData"))
	secret := secretMAC.Sum(nil)
	dataMAC := hmac.New(sha256.New, secret)
	_, _ = dataMAC.Write([]byte(checkString))
	provided, _ := hex.DecodeString(providedHash)
	if !hmac.Equal(dataMAC.Sum(nil), provided) {
		return TelegramUser{}, ErrInvalidInitData
	}

	authDate, err := strconv.ParseInt(values.Get("auth_date"), 10, 64)
	if err != nil || authDate <= 0 {
		return TelegramUser{}, ErrInvalidInitData
	}
	issuedAt := time.Unix(authDate, 0)
	age := v.now().Sub(issuedAt)
	if age < -time.Minute || age > v.maxAge {
		return TelegramUser{}, ErrInvalidInitData
	}
	var user TelegramUser
	if err := json.Unmarshal([]byte(values.Get("user")), &user); err != nil || user.ID <= 0 {
		return TelegramUser{}, ErrInvalidInitData
	}
	return user, nil
}
