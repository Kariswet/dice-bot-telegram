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
	Name         string
	Emoji        string
	Bet          int64
	AllIn        bool
	Amount       int64
	All          bool
	PetBuy       bool
	Animal       string
	Product      string
	Meat         bool
	Tier         string
	Item         string
	ItemUse      bool
	Recipient    string
	TransferType string
	Crop         string
	FarmPlant    bool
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
	case "help", "register", "balance", "daily", "gift":
		if len(fields) != 1 {
			return Command{}, false
		}
		return Command{Name: name}, true
	case "raid":
		if len(fields) > 2 {
			return Command{}, false
		}
		tier := "easy"
		if len(fields) == 2 {
			tier = strings.ToLower(fields[1])
		}
		if tier != "easy" && tier != "normal" && tier != "hard" {
			return Command{}, false
		}
		return Command{Name: name, Tier: tier}, true
	case "send":
		if len(fields) < 4 || len(fields) > 5 || strings.TrimPrefix(fields[1], "@") == "" {
			return Command{}, false
		}
		target := strings.TrimPrefix(fields[1], "@")
		transferType := strings.ToLower(fields[2])
		if transferType == "gold" && len(fields) == 4 {
			amount, err := strconv.ParseInt(fields[3], 10, 64)
			if err == nil && amount > 0 && amount <= 1_000_000_000 {
				return Command{Name: name, Recipient: target, TransferType: transferType, Amount: amount}, true
			}
		}
		if transferType == "item" && len(fields) == 5 {
			amount, err := strconv.ParseInt(fields[4], 10, 64)
			item := strings.ToLower(fields[3])
			if err == nil && amount > 0 && amount <= 1_000_000_000 && (supportedProduct(item) || supportedFarmItem(item)) {
				return Command{Name: name, Recipient: target, TransferType: transferType, Item: item, Amount: amount}, true
			}
		}
		if transferType == "pet" && (len(fields) == 4 || len(fields) == 5) && supportedAnimal(fields[3]) {
			amount := int64(1)
			if len(fields) == 5 {
				parsed, err := strconv.ParseInt(fields[4], 10, 64)
				if err != nil || parsed <= 0 || parsed > MaximumAnimals {
					return Command{}, false
				}
				amount = parsed
			}
			return Command{Name: name, Recipient: target, TransferType: transferType, Animal: strings.ToLower(fields[3]), Amount: amount}, true
		}
		return Command{}, false
	case "play":
		return parsePlayCommand(fields[1:])
	case "all":
		cmd, ok := parseAllInCommand(fields[1:])
		cmd.Name = name
		return cmd, ok
	case "borrow", "pay":
		if len(fields) != 2 {
			return Command{}, false
		}
		if name == "pay" && strings.EqualFold(fields[1], "all") {
			return Command{Name: name, All: true}, true
		}
		amount, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || amount <= 0 || amount > 1_000_000_000 {
			return Command{}, false
		}
		return Command{Name: name, Amount: amount}, true
	case "debt", "harvest":
		if len(fields) != 1 {
			return Command{}, false
		}
		return Command{Name: name}, true
	case "farm":
		if len(fields) == 1 {
			return Command{Name: name}, true
		}
		if (len(fields) != 3 && len(fields) != 4) || !strings.EqualFold(fields[1], "plant") || !supportedCrop(fields[2]) {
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
		return Command{Name: name, FarmPlant: true, Crop: strings.ToLower(fields[2]), Amount: amount}, true
	case "item":
		if len(fields) == 1 {
			return Command{Name: name}, true
		}
		if (len(fields) != 3 && len(fields) != 4) || !strings.EqualFold(fields[1], "use") || !supportedFarmItem(fields[2]) {
			return Command{}, false
		}
		amount := int64(1)
		if len(fields) == 4 {
			parsed, err := strconv.ParseInt(fields[3], 10, 64)
			if err != nil || parsed < 1 || parsed > 100 {
				return Command{}, false
			}
			amount = parsed
		}
		return Command{Name: name, Item: strings.ToLower(fields[2]), ItemUse: true, Amount: amount}, true
	case "pet":
		if len(fields) == 1 {
			return Command{Name: name}, true
		}
		if (len(fields) == 2 || len(fields) == 3) && supportedAnimal(fields[1]) {
			amount := int64(1)
			if len(fields) == 3 {
				parsed, err := strconv.ParseInt(fields[2], 10, 64)
				if err != nil || parsed <= 0 || parsed > MaximumAnimals {
					return Command{}, false
				}
				amount = parsed
			}
			return Command{Name: name, PetBuy: true, Animal: animalType(fields[1]), Amount: amount}, true
		}
		return Command{}, false
	case "sell":
		if len(fields) == 3 && supportedProduct(fields[1]) {
			if strings.EqualFold(fields[2], "all") {
				return Command{Name: name, Product: productType(fields[1]), All: true}, true
			}
			amount, err := strconv.ParseInt(fields[2], 10, 64)
			if err != nil || amount <= 0 || amount > 1_000_000_000 {
				return Command{}, false
			}
			return Command{Name: name, Product: productType(fields[1]), Amount: amount}, true
		}
		if len(fields) < 3 || len(fields) > 4 || (!strings.EqualFold(fields[1], "animal") && !strings.EqualFold(fields[1], "meat")) || !supportedAnimal(fields[2]) {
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
		return Command{Name: name, Animal: animalType(fields[2]), Amount: amount, Meat: strings.EqualFold(fields[1], "meat")}, true
	default:
		return Command{}, false
	}
}

func supportedFarmItem(item string) bool {
	return strings.EqualFold(item, "radio") || strings.EqualFold(item, "fertilizer")
}

func supportedCrop(crop string) bool {
	return strings.EqualFold(crop, "wheat") || strings.EqualFold(crop, "corn") || strings.EqualFold(crop, "carrot")
}

const DefaultBet = int64(100)

func supportedAnimal(animal string) bool {
	return strings.EqualFold(animal, "chicken") || strings.EqualFold(animal, "cow") || strings.EqualFold(animal, "sheep") || strings.EqualFold(animal, "duck") || strings.EqualFold(animal, "goat")
}

func animalType(animal string) string {
	return strings.ToLower(animal)
}

func parsePlayCommand(args []string) (Command, bool) {
	cmd := Command{Name: "play", Emoji: defaultDiceEmoji, Bet: DefaultBet}
	if len(args) == 0 {
		return cmd, true
	}
	if len(args) > 2 {
		return Command{}, false
	}
	if strings.EqualFold(args[0], "all") {
		cmd.AllIn = true
		if len(args) == 2 {
			emoji, ok := gameEmoji(args[1])
			if !ok {
				return Command{}, false
			}
			cmd.Emoji = emoji
		}
		return cmd, true
	}
	if emoji, ok := gameEmoji(args[0]); ok {
		cmd.Emoji = emoji
		if len(args) == 2 {
			bet, err := strconv.ParseInt(args[1], 10, 64)
			if err != nil || bet <= 0 || bet > 1_000_000_000 {
				return Command{}, false
			}
			cmd.Bet = bet
		}
		return cmd, true
	}
	bet, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || bet <= 0 || bet > 1_000_000_000 {
		return Command{}, false
	}
	cmd.Bet = bet
	return cmd, len(args) == 1
}

func parseAllInCommand(args []string) (Command, bool) {
	cmd := Command{Name: "all", Emoji: defaultDiceEmoji, AllIn: true}
	if len(args) == 1 {
		emoji, ok := gameEmoji(args[0])
		if !ok {
			return Command{}, false
		}
		cmd.Emoji = emoji
	} else if len(args) > 1 {
		return Command{}, false
	}
	return cmd, true
}

func gameEmoji(game string) (string, bool) {
	switch strings.ToLower(game) {
	case "dice":
		return "🎲", true
	case "dart":
		return "🎯", true
	case "basket", "basketball":
		return "🏀", true
	case "penalty", "football":
		return "⚽", true
	case "bowling":
		return "🎳", true
	case "slot":
		return "🎰", true
	default:
		return "", false
	}
}

func supportedProduct(product string) bool {
	switch strings.ToLower(product) {
	case "egg", "milk", "wool", "wheat", "corn", "carrot":
		return true
	default:
		return false
	}
}

func productType(product string) string { return strings.ToLower(product) }

func IsWinningRoll(emoji string, value int) bool {
	if emoji == "🎰" {
		// Telegram's slot result encodes each reel in two bits. These values
		// correspond to the same symbol on all three reels.
		return value == 1 || value == 22 || value == 43 || value == 64
	}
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
