package controller

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"rpg-crawler/auth"
	"rpg-crawler/game"
	"rpg-crawler/service"

	"github.com/gin-gonic/gin"
)

type memoryPlayers struct {
	mu      sync.Mutex
	players map[int64]game.Player
}

func newMemoryPlayers() *memoryPlayers                       { return &memoryPlayers{players: make(map[int64]game.Player)} }
func (m *memoryPlayers) EnsureIndexes(context.Context) error { return nil }
func (m *memoryPlayers) Create(_ context.Context, p game.Player) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.players[p.TelegramID]; exists {
		return false, nil
	}
	m.players[p.TelegramID] = p
	return true, nil
}
func (m *memoryPlayers) Get(_ context.Context, id int64) (game.Player, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, exists := m.players[id]
	if !exists {
		return game.Player{}, game.ErrPlayerNotFound
	}
	return p, nil
}
func (m *memoryPlayers) Save(_ context.Context, p game.Player) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.players[p.TelegramID] = p
	return nil
}

func TestAPIRequiresValidInitDataAndServesPlayerActions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const token = "api-test-token"
	players := newMemoryPlayers()
	app := NewAPIRouter(service.NewGame(players, game.NewEngine(func(int) int { return 0 })), auth.NewTelegramInitDataValidator(token, time.Hour), nil)
	initData := apiTestInitData(token, time.Now().UTC().Truncate(time.Second), 9001)

	unauthorized := httptest.NewRecorder()
	app.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/api/v1/player", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want %d", unauthorized.Code, http.StatusUnauthorized)
	}

	session := apiRequest(app, http.MethodPost, "/api/v1/session", initData)
	if session.Code != http.StatusOK {
		t.Fatalf("session status = %d, body=%s", session.Code, session.Body.String())
	}
	var sessionBody map[string]any
	if err := json.Unmarshal(session.Body.Bytes(), &sessionBody); err != nil {
		t.Fatal(err)
	}
	player, ok := sessionBody["data"].(map[string]any)
	if !ok || player["telegram_id"] != float64(9001) {
		t.Fatalf("session player payload = %#v", sessionBody["data"])
	}

	start := apiRequest(app, http.MethodPost, "/api/v1/dungeon/start", initData)
	if start.Code != http.StatusOK {
		t.Fatalf("start status = %d, body=%s", start.Code, start.Body.String())
	}
	var startBody map[string]any
	if err := json.Unmarshal(start.Body.Bytes(), &startBody); err != nil {
		t.Fatal(err)
	}
	data := startBody["data"].(map[string]any)
	if data["player"].(map[string]any)["run"].(map[string]any)["active"] != true {
		t.Fatalf("dungeon not active in response: %#v", data)
	}
	attack := apiRequest(app, http.MethodPost, "/api/v1/actions/attack", initData)
	if attack.Code != http.StatusOK {
		t.Fatalf("attack status = %d, body=%s", attack.Code, attack.Body.String())
	}
	var attackBody map[string]any
	if err := json.Unmarshal(attack.Body.Bytes(), &attackBody); err != nil {
		t.Fatal(err)
	}
	if attackBody["data"].(map[string]any)["events"] == nil {
		t.Fatalf("attack response is missing structured events: %#v", attackBody)
	}

	swagger := httptest.NewRecorder()
	app.ServeHTTP(swagger, httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil))
	if swagger.Code != http.StatusOK {
		t.Fatalf("swagger document status = %d", swagger.Code)
	}
}

func apiRequest(handler http.Handler, method, path, initData string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	request.Header.Set("X-Telegram-Init-Data", initData)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func apiTestInitData(token string, issuedAt time.Time, userID int64) string {
	values := url.Values{
		"auth_date": {strconv.FormatInt(issuedAt.Unix(), 10)},
		"query_id":  {"query-test"},
		"user":      {`{"id":` + strconv.FormatInt(userID, 10) + `,"first_name":"Api Tester"}`},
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
