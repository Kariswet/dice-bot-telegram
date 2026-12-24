package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type Telegram struct {
	token  string
	client *http.Client
}
type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message"`
}
type Message struct {
	Text string `json:"text"`
	Chat struct {
		ID int64 `json:"id"`
	} `json:"chat"`
	From *User `json:"from"`
}
type User struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	IsBot     bool   `json:"is_bot"`
}
type apiResult[T any] struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
	Result      T      `json:"result"`
}

func NewTelegram(token string) *Telegram {
	return &Telegram{token: token, client: &http.Client{Timeout: 40 * time.Second}}
}

func (t *Telegram) GetUpdates(ctx context.Context, offset int64) ([]Update, error) {
	form := url.Values{"offset": {strconv.FormatInt(offset, 10)}, "timeout": {"30"}, "allowed_updates": {`["message"]`}}
	var updates []Update
	if err := t.call(ctx, "getUpdates", form, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

func (t *Telegram) SendMessage(ctx context.Context, chatID int64, text string) error {
	form := url.Values{"chat_id": {strconv.FormatInt(chatID, 10)}, "text": {text}}
	return t.call(ctx, "sendMessage", form, nil)
}

func (t *Telegram) call(ctx context.Context, method string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+t.token+"/"+method, bytes.NewBufferString(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("Telegram %s: %w", method, err)
	}
	defer resp.Body.Close()
	var result apiResult[json.RawMessage]
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("decode Telegram %s response: %w", method, err)
	}
	if !result.OK {
		return fmt.Errorf("Telegram %s failed: %s", method, result.Description)
	}
	if out != nil {
		if err := json.Unmarshal(result.Result, out); err != nil {
			return fmt.Errorf("decode Telegram %s result: %w", method, err)
		}
	}
	return nil
}
