package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"dice-bot-telegram/model"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestParseCommand(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantName    string
		wantEmoji   string
		wantBet     int64
		wantAllIn   bool
		wantAmount  int64
		wantAll     bool
		wantPetBuy  bool
		wantAnimal  string
		wantProduct string
		wantMeat    bool
		wantOK      bool
	}{
		{name: "default play", input: "/play", wantName: "play", wantEmoji: "🎲", wantBet: DefaultBet, wantOK: true},
		{name: "dart by name", input: "/play@DiceBot dart 250", wantName: "play", wantEmoji: "🎯", wantBet: 250, wantOK: true},
		{name: "slot by name", input: "/play slot", wantName: "play", wantEmoji: "🎰", wantBet: DefaultBet, wantOK: true},
		{name: "penalty maps to football", input: "/play penalty", wantName: "play", wantEmoji: "⚽", wantBet: DefaultBet, wantOK: true},
		{name: "basket maps to basketball", input: "/play basket", wantName: "play", wantEmoji: "🏀", wantBet: DefaultBet, wantOK: true},
		{name: "all in command", input: "/all", wantName: "all", wantEmoji: "🎲", wantAllIn: true, wantOK: true},
		{name: "all in with game", input: "/all dart", wantName: "all", wantEmoji: "🎯", wantAllIn: true, wantOK: true},
		{name: "borrow", input: "/borrow 500", wantName: "borrow", wantAmount: 500, wantOK: true},
		{name: "pay all", input: "/pay all", wantName: "pay", wantAll: true, wantOK: true},
		{name: "debt", input: "/debt", wantName: "debt", wantOK: true},
		{name: "pet list", input: "/pet", wantName: "pet", wantOK: true},
		{name: "buy chicken", input: "/pet chicken", wantName: "pet", wantPetBuy: true, wantAnimal: "chicken", wantAmount: 1, wantOK: true},
		{name: "buy multiple cows", input: "/pet cow 4", wantName: "pet", wantPetBuy: true, wantAnimal: "cow", wantAmount: 4, wantOK: true},
		{name: "buy sheep", input: "/pet sheep 2", wantName: "pet", wantPetBuy: true, wantAnimal: "sheep", wantAmount: 2, wantOK: true},
		{name: "sell all eggs", input: "/sell egg all", wantName: "sell", wantAll: true, wantProduct: "egg", wantOK: true},
		{name: "sell wool", input: "/sell wool 3", wantName: "sell", wantProduct: "wool", wantAmount: 3, wantOK: true},
		{name: "sell cow meat", input: "/sell meat cow 2", wantName: "sell", wantAnimal: "cow", wantAmount: 2, wantMeat: true, wantOK: true},
		{name: "sell chicken live", input: "/sell animal chicken", wantName: "sell", wantAnimal: "chicken", wantAmount: 1, wantOK: true},
		{name: "harvest", input: "/harvest", wantName: "harvest", wantOK: true},
		{name: "register", input: "/register", wantName: "register", wantOK: true},
		{name: "old dice command rejected", input: "/dice"},
		{name: "unsupported emoji", input: "/play 🐈"},
		{name: "too many args", input: "/play dart extra"},
		{name: "invalid bet", input: "/play 0"},
		{name: "not command", input: "🎲"},
		{name: "help", input: "/help", wantName: "help", wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseCommand(tt.input)
			if ok != tt.wantOK {
				t.Fatalf("ParseCommand() ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && got.Emoji != tt.wantEmoji {
				t.Errorf("ParseCommand() emoji = %q, want %q", got.Emoji, tt.wantEmoji)
			}
			if ok && got.Name != tt.wantName {
				t.Errorf("ParseCommand() name = %q, want %q", got.Name, tt.wantName)
			}
			if ok && got.Bet != tt.wantBet {
				t.Errorf("ParseCommand() bet = %d, want %d", got.Bet, tt.wantBet)
			}
			if ok && got.AllIn != tt.wantAllIn {
				t.Errorf("ParseCommand() all-in = %v, want %v", got.AllIn, tt.wantAllIn)
			}
			if ok && got.Amount != tt.wantAmount {
				t.Errorf("ParseCommand() amount = %d, want %d", got.Amount, tt.wantAmount)
			}
			if ok && got.All != tt.wantAll {
				t.Errorf("ParseCommand() all = %v, want %v", got.All, tt.wantAll)
			}
			if ok && got.PetBuy != tt.wantPetBuy {
				t.Errorf("ParseCommand() pet buy = %v, want %v", got.PetBuy, tt.wantPetBuy)
			}
			if ok && got.Animal != tt.wantAnimal {
				t.Errorf("ParseCommand() animal = %q, want %q", got.Animal, tt.wantAnimal)
			}
			if ok && got.Product != tt.wantProduct {
				t.Errorf("ParseCommand() product = %q, want %q", got.Product, tt.wantProduct)
			}
			if ok && got.Meat != tt.wantMeat {
				t.Errorf("ParseCommand() meat = %v, want %v", got.Meat, tt.wantMeat)
			}
		})
	}
}

func TestIsWinningRoll(t *testing.T) {
	for _, test := range []struct {
		emoji string
		value int
		want  bool
	}{
		{emoji: "🎲", value: 6, want: true},
		{emoji: "🎲", value: 5, want: true},
		{emoji: "🎲", value: 4, want: false},
		{emoji: "🏀", value: 5, want: true},
		{emoji: "⚽", value: 4, want: true},
		{emoji: "⚽", value: 3, want: false},
		{emoji: "🎰", value: 64, want: true},
		{emoji: "🎰", value: 63, want: false},
	} {
		if got := IsWinningRoll(test.emoji, test.value); got != test.want {
			t.Errorf("IsWinningRoll(%q, %d) = %v, want %v", test.emoji, test.value, got, test.want)
		}
	}
}

func TestCalculatePetProductionCountsCompleteTwelveHourCycles(t *testing.T) {
	now := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC)
	lots := []model.PetLot{
		{Type: "chicken", Count: 2, ProductionAt: now.Add(-25 * time.Hour)},
		{Type: "chicken", Count: 1, ProductionAt: now.Add(-11 * time.Hour)},
		{Type: "duck", Count: 1, ProductionAt: now.Add(-48 * time.Hour)},
	}

	eggs, milk, wool, updated := calculatePetProduction(lots, now)
	if eggs != 4 || milk != 0 || wool != 0 {
		t.Fatalf("calculatePetProduction() = (%d eggs, %d milk, %d wool), want (4, 0, 0)", eggs, milk, wool)
	}
	if want := now.Add(-time.Hour); !updated[0].ProductionAt.Equal(want) {
		t.Errorf("first production time = %v, want %v", updated[0].ProductionAt, want)
	}
	if !updated[1].ProductionAt.Equal(lots[1].ProductionAt) {
		t.Errorf("not-ready chicken production time changed: %v", updated[1].ProductionAt)
	}
	if !updated[2].ProductionAt.Equal(lots[2].ProductionAt) {
		t.Errorf("unsupported pet production time changed: %v", updated[2].ProductionAt)
	}
}

func TestCowProducesMilkEveryTwelveHours(t *testing.T) {
	now := time.Date(2026, time.December, 19, 12, 0, 0, 0, time.UTC)
	lots := []model.PetLot{{Type: "cow", Count: 1, ProductionAt: now.Add(-24 * time.Hour)}}
	eggs, milk, wool, _ := calculatePetProduction(lots, now)
	if eggs != 0 || milk != 2 || wool != 0 {
		t.Fatalf("calculatePetProduction() = (%d eggs, %d milk, %d wool), want (0, 2, 0)", eggs, milk, wool)
	}
}

func TestSheepProducesWoolEveryTwelveHours(t *testing.T) {
	now := time.Date(2026, time.December, 19, 12, 0, 0, 0, time.UTC)
	lots := []model.PetLot{{Type: "sheep", Count: 3, ProductionAt: now.Add(-24 * time.Hour)}}
	eggs, milk, wool, _ := calculatePetProduction(lots, now)
	if eggs != 0 || milk != 0 || wool != 6 {
		t.Fatalf("calculatePetProduction() = (%d eggs, %d milk, %d wool), want (0, 0, 6)", eggs, milk, wool)
	}
}

func TestAnimalSaleValuesAreBelowPurchasePrices(t *testing.T) {
	for _, animal := range []string{"chicken", "cow", "sheep"} {
		purchase := animalPurchasePrice(animal)
		if live := animalSalePrice(animal, false); live >= purchase {
			t.Errorf("live sale price for %s = %d, want below purchase price %d", animal, live, purchase)
		}
		if meat := animalSalePrice(animal, true); meat >= purchase {
			t.Errorf("meat sale value for %s = %d, want below purchase price %d", animal, meat, purchase)
		}
	}
}

func TestSendDiceUsesTelegramAPIAndThread(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/bottest-token/sendDice" {
			t.Errorf("request path = %q", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("ParseForm() error = %v", err)
		}
		want := url.Values{"chat_id": {"-100123"}, "emoji": {"🎯"}, "message_thread_id": {"42"}}
		if r.PostForm.Encode() != want.Encode() {
			t.Errorf("request form = %v, want %v", r.PostForm, want)
		}
		body, _ := json.Marshal(map[string]any{
			"ok": true,
			"result": map[string]any{
				"message_id": 9,
				"dice":       map[string]any{"emoji": "🎯", "value": 6},
			},
		})
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})}

	svc := NewTelegramService("test-token")
	svc.apiBaseURL = "http://telegram.test"
	svc.client = client
	dice, err := svc.SendDice(context.Background(), -100123, 42, "🎯")
	if err != nil {
		t.Fatalf("SendDice() error = %v", err)
	}
	if dice.Emoji != "🎯" || dice.Value != 6 {
		t.Errorf("SendDice() = %+v, want 🎯 value 6", dice)
	}
}

func TestSendMentionMessageEscapesHTMLAndMentionsByTelegramID(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/bottest-token/sendMessage" {
			t.Errorf("request path = %q", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("ParseForm() error = %v", err)
		}
		if got := r.PostForm.Get("parse_mode"); got != "HTML" {
			t.Errorf("parse_mode = %q, want HTML", got)
		}
		if got, want := r.PostForm.Get("text"), `<a href="tg://user?id=987654">A &lt;B&gt;</a> result &amp; reward`; got != want {
			t.Errorf("text = %q, want %q", got, want)
		}
		body := `{"ok":true,"result":{}}`
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}

	svc := NewTelegramService("test-token")
	svc.apiBaseURL = "http://telegram.test"
	svc.client = client
	if err := svc.SendMentionMessage(context.Background(), -100123, 42, 987654, "A <B>", "result & reward"); err != nil {
		t.Fatalf("SendMentionMessage() error = %v", err)
	}
}

func TestTelegramAPIErrorIsReturned(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		body := `{"ok":false,"description":"Bad Request: chat not found"}`
		return &http.Response{StatusCode: http.StatusBadRequest, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}

	svc := NewTelegramService("test-token")
	svc.apiBaseURL = "http://telegram.test"
	svc.client = client
	_, err := svc.SendDice(context.Background(), -100123, 0, "🎲")
	if err == nil {
		t.Fatal("SendDice() error = nil, want Telegram API error")
	}
}
