package service

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAPIBaseURL = "https://api.telegram.org"
	defaultDiceEmoji  = "🎲"
)

var supportedDiceEmojis = map[string]struct{}{
	"🎲": {},
	"🎯": {},
	"🏀": {},
	"⚽": {},
	"🎳": {},
	"🎰": {},
}

type TelegramService struct {
	token      string
	apiBaseURL string
	client     *http.Client
}

func NewTelegramService(token string) *TelegramService {
	return &TelegramService{
		token:      token,
		apiBaseURL: defaultAPIBaseURL,
		client:     &http.Client{Timeout: 70 * time.Second},
	}
}

type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message"`
}

type Message struct {
	MessageID       int64  `json:"message_id"`
	MessageThreadID int64  `json:"message_thread_id"`
	Text            string `json:"text"`
	Chat            Chat   `json:"chat"`
	From            *User  `json:"from"`
}

type Chat struct {
	ID int64 `json:"id"`
}

type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

type Dice struct {
	Emoji string `json:"emoji"`
	Value int    `json:"value"`
}

type sentMessage struct {
	MessageID int64 `json:"message_id"`
	Dice      Dice  `json:"dice"`
}

type apiResponse[T any] struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
	Result      T      `json:"result"`
}

type Command struct {
	Name    string
	Emoji   string
	Bet     int64
	AllIn   bool
	Amount  int64
	All     bool
	PetBuy  bool
	Animal  string
	Product string
	Meat    bool
}

func ParseCommand(text string) (Command, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return Command{}, false
	}

	name := strings.TrimPrefix(fields[0], "/")
	if botAt := strings.IndexByte(name, '@'); botAt >= 0 {
		name = name[:botAt]
	}
	name = strings.ToLower(name)
	if name == "start" {
		name = "help"
	}
	switch name {
	case "help", "register", "balance", "daily":
		if len(fields) != 1 {
			return Command{}, false
		}
		return Command{Name: name}, true
	case "dice", "roll":
		return parseDiceCommand(name, fields[1:])
	case "all":
		cmd, ok := parseAllInCommand(fields[1:])
		cmd.Name = name
		return cmd, ok
	case "pinjam", "bayar":
		if len(fields) != 2 {
			return Command{}, false
		}
		if name == "bayar" && strings.EqualFold(fields[1], "all") {
			return Command{Name: name, All: true}, true
		}
		amount, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || amount <= 0 || amount > 1_000_000_000 {
			return Command{}, false
		}
		return Command{Name: name, Amount: amount}, true
	case "hutang", "panen":
		if len(fields) != 1 {
			return Command{}, false
		}
		return Command{Name: name}, true
	case "pet":
		if len(fields) == 1 {
			return Command{Name: name}, true
		}
		if len(fields) == 2 && supportedAnimal(fields[1]) {
			return Command{Name: name, PetBuy: true, Animal: animalType(fields[1])}, true
		}
		if len(fields) == 3 && strings.EqualFold(fields[1], "beli") && supportedAnimal(fields[2]) {
			return Command{Name: name, PetBuy: true, Animal: animalType(fields[2])}, true
		}
		return Command{}, false
	case "jual":
		if len(fields) == 3 && (strings.EqualFold(fields[1], "telur") || strings.EqualFold(fields[1], "susu")) {
			if strings.EqualFold(fields[2], "all") {
				return Command{Name: name, Product: strings.ToLower(fields[1]), All: true}, true
			}
			amount, err := strconv.ParseInt(fields[2], 10, 64)
			if err != nil || amount <= 0 || amount > 1_000_000_000 {
				return Command{}, false
			}
			return Command{Name: name, Product: strings.ToLower(fields[1]), Amount: amount}, true
		}
		if len(fields) < 3 || len(fields) > 4 || (!strings.EqualFold(fields[1], "ternak") && !strings.EqualFold(fields[1], "daging")) || !supportedAnimal(fields[2]) {
			return Command{}, false
		}
		amount := int64(1)
		if len(fields) == 4 {
			parsed, err := strconv.ParseInt(fields[3], 10, 64)
			if err != nil || parsed <= 0 || parsed > 100 {
				return Command{}, false
			}
			amount = parsed
		}
		return Command{Name: name, Animal: animalType(fields[2]), Amount: amount, Meat: strings.EqualFold(fields[1], "daging")}, true
	default:
		return Command{}, false
	}
}

const DefaultBet = int64(100)

func supportedAnimal(animal string) bool {
	return strings.EqualFold(animal, "ayam") || strings.EqualFold(animal, "sapi")
}

func animalType(animal string) string {
	if strings.EqualFold(animal, "sapi") {
		return "cow"
	}
	return "chicken"
}

func parseDiceCommand(name string, args []string) (Command, bool) {
	cmd := Command{Name: name, Emoji: defaultDiceEmoji, Bet: DefaultBet}
	if len(args) > 0 && strings.EqualFold(args[0], "all") {
		allIn, ok := parseAllInCommand(args[1:])
		allIn.Name = name
		return allIn, ok
	}
	if len(args) > 2 {
		return Command{}, false
	}
	if len(args) == 0 {
		return cmd, true
	}
	if _, ok := supportedDiceEmojis[args[0]]; ok {
		cmd.Emoji = args[0]
		if len(args) == 2 {
			return Command{}, false
		}
		return cmd, true
	}
	bet, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || bet <= 0 || bet > 1_000_000_000 {
		return Command{}, false
	}
	cmd.Bet = bet
	if len(args) == 2 {
		if _, ok := supportedDiceEmojis[args[1]]; !ok {
			return Command{}, false
		}
		cmd.Emoji = args[1]
	}
	return cmd, true
}

func parseAllInCommand(args []string) (Command, bool) {
	cmd := Command{Name: "all", Emoji: defaultDiceEmoji, AllIn: true}
	if len(args) > 1 {
		return Command{}, false
	}
	if len(args) == 1 {
		if _, ok := supportedDiceEmojis[args[0]]; !ok {
			return Command{}, false
		}
		cmd.Emoji = args[0]
	}
	return cmd, true
}

func IsWinningRoll(emoji string, value int) bool {
	minimumWinningValue := map[string]int{"🎲": 5, "🎯": 5, "🎳": 5, "🏀": 4, "⚽": 4, "🎰": 64}
	return value >= minimumWinningValue[emoji] && minimumWinningValue[emoji] > 0
}

func (s *TelegramService) GetUpdates(ctx context.Context, offset int64) ([]Update, error) {
	values := url.Values{}
	values.Set("timeout", "50")
	values.Set("offset", fmt.Sprint(offset))
	values.Set("allowed_updates", `["message"]`)
	var updates []Update
	if err := s.call(ctx, "getUpdates", values, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

func (s *TelegramService) SendDice(ctx context.Context, chatID, threadID int64, emoji string) (Dice, error) {
	values := url.Values{}
	values.Set("chat_id", fmt.Sprint(chatID))
	values.Set("emoji", emoji)
	if threadID != 0 {
		values.Set("message_thread_id", fmt.Sprint(threadID))
	}
	var sent sentMessage
	if err := s.call(ctx, "sendDice", values, &sent); err != nil {
		return Dice{}, err
	}
	return sent.Dice, nil
}

func (s *TelegramService) SendMessage(ctx context.Context, chatID, threadID int64, text string) error {
	values := url.Values{}
	values.Set("chat_id", fmt.Sprint(chatID))
	values.Set("text", text)
	if threadID != 0 {
		values.Set("message_thread_id", fmt.Sprint(threadID))
	}
	return s.call(ctx, "sendMessage", values, nil)
}

func (s *TelegramService) SendMentionMessage(ctx context.Context, chatID, threadID, userID int64, name, text string) error {
	if userID <= 0 {
		return fmt.Errorf("cannot mention user with invalid Telegram ID")
	}
	if strings.TrimSpace(name) == "" {
		name = fmt.Sprintf("User %d", userID)
	}
	values := url.Values{}
	values.Set("chat_id", fmt.Sprint(chatID))
	values.Set("text", fmt.Sprintf(`<a href="tg://user?id=%d">%s</a> %s`, userID, html.EscapeString(name), html.EscapeString(text)))
	values.Set("parse_mode", "HTML")
	if threadID != 0 {
		values.Set("message_thread_id", fmt.Sprint(threadID))
	}
	return s.call(ctx, "sendMessage", values, nil)
}

func (s *TelegramService) call(ctx context.Context, method string, values url.Values, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.apiBaseURL+"/bot"+s.token+"/"+method, strings.NewReader(values.Encode()))
	if err != nil {
		return fmt.Errorf("create %s request: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("call Telegram %s: %w", method, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("read Telegram %s response: %w", method, err)
	}
	var decoded apiResponse[json.RawMessage]
	if err := json.Unmarshal(data, &decoded); err != nil {
		return fmt.Errorf("decode Telegram %s response: %w", method, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !decoded.OK {
		if decoded.Description == "" {
			decoded.Description = resp.Status
		}
		return fmt.Errorf("Telegram %s failed: %s", method, decoded.Description)
	}
	if result != nil {
		if err := json.Unmarshal(decoded.Result, result); err != nil {
			return fmt.Errorf("decode Telegram %s result: %w", method, err)
		}
	}
	return nil
}
