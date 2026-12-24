package service

import (
	"context"
	"sync"
	"testing"

	"rpg-crawler/game"
)

type testPlayers struct {
	mu sync.Mutex
	p  map[int64]game.Player
}

func newTestPlayers(p game.Player) *testPlayers {
	return &testPlayers{p: map[int64]game.Player{p.TelegramID: p}}
}
func (*testPlayers) EnsureIndexes(context.Context) error               { return nil }
func (*testPlayers) Create(context.Context, game.Player) (bool, error) { return false, nil }
func (r *testPlayers) Get(_ context.Context, id int64) (game.Player, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.p[id]
	if !ok {
		return game.Player{}, game.ErrPlayerNotFound
	}
	return p, nil
}
func (r *testPlayers) Save(_ context.Context, p game.Player) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.p[p.TelegramID] = p
	return nil
}

func TestGameSerializesActionsForSamePlayer(t *testing.T) {
	p := game.NewPlayer(21, "Ari")
	p.Run = game.DungeonRun{Active: true, Floor: 1, EnemyName: "Rat", EnemyHP: 1000, EnemyMaxHP: 1000}
	players := newTestPlayers(p)
	service := NewGame(players, game.NewEngine(func(int) int { return 0 }))
	var workers sync.WaitGroup
	for range 3 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if _, err := service.Attack(context.Background(), p.TelegramID); err != nil {
				t.Error(err)
			}
		}()
	}
	workers.Wait()
	got, err := service.GetPlayer(context.Background(), p.TelegramID)
	if err != nil {
		t.Fatal(err)
	}
	if got.HP != 27 || got.Run.EnemyHP != 979 {
		t.Fatalf("after 3 attacks player state = %+v", got)
	}
}
