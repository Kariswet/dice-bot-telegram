package service

import (
	"context"
	"rpg-crawler/game"
	"sync"
)

var ErrPlayerNotFound = game.ErrPlayerNotFound

type PlayerRepository interface {
	Create(context.Context, game.Player) (bool, error)
	Get(context.Context, int64) (game.Player, error)
	Save(context.Context, game.Player) error
	EnsureIndexes(context.Context) error
}

type Game struct {
	players PlayerRepository
	engine  *game.Engine
	locks   sync.Map
}

func NewGame(players PlayerRepository, engine *game.Engine) *Game {
	if engine == nil {
		engine = game.NewEngine(nil)
	}
	return &Game{players: players, engine: engine}
}

func (g *Game) EnsureIndexes(ctx context.Context) error { return g.players.EnsureIndexes(ctx) }

func (g *Game) CreatePlayer(ctx context.Context, id int64, name string) (game.Player, bool, error) {
	p := game.NewPlayer(id, name)
	created, err := g.players.Create(ctx, p)
	if err != nil {
		return game.Player{}, false, err
	}
	if !created {
		existing, err := g.GetPlayer(ctx, id)
		return existing, false, err
	}
	return p, true, nil
}

func (g *Game) GetPlayer(ctx context.Context, id int64) (game.Player, error) {
	return g.players.Get(ctx, id)
}

func (g *Game) StartDungeon(ctx context.Context, id int64) (game.Outcome, error) {
	return g.apply(ctx, id, g.engine.StartDungeon)
}
func (g *Game) Attack(ctx context.Context, id int64) (game.Outcome, error) {
	return g.apply(ctx, id, g.engine.Attack)
}
func (g *Game) UsePotion(ctx context.Context, id int64) (game.Outcome, error) {
	return g.apply(ctx, id, g.engine.UsePotion)
}
func (g *Game) Escape(ctx context.Context, id int64) (game.Outcome, error) {
	return g.apply(ctx, id, g.engine.Escape)
}
func (g *Game) Rest(ctx context.Context, id int64) (game.Outcome, error) {
	return g.apply(ctx, id, g.engine.Rest)
}

func (g *Game) apply(ctx context.Context, id int64, action func(game.Player) game.Outcome) (game.Outcome, error) {
	lockValue, _ := g.locks.LoadOrStore(id, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()

	p, err := g.players.Get(ctx, id)
	if err != nil {
		return game.Outcome{}, err
	}
	out := action(p)
	if out.Changed {
		if err := g.players.Save(ctx, out.Player); err != nil {
			return game.Outcome{}, err
		}
	}
	return out, nil
}
