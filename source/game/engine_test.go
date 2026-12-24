package game

import "testing"

func TestStartDungeon(t *testing.T) {
	engine := NewEngine(func(int) int { return 0 })
	p := NewPlayer(42, "Ari")
	out := engine.StartDungeon(p)
	if !out.Changed || !out.Player.Run.Active || out.Player.Run.Floor != 1 {
		t.Fatalf("StartDungeon() = %+v", out)
	}
	if out.Player.Run.EnemyName != "Cave Rat" || out.Player.Run.EnemyHP != 18 {
		t.Fatalf("unexpected enemy: %+v", out.Player.Run)
	}
	resumed := engine.StartDungeon(out.Player)
	if resumed.Changed || resumed.Player.Run.EnemyHP != 18 || resumed.Events[0].Type != "run_active" {
		t.Fatalf("starting an active run should preserve the encounter: %+v", resumed)
	}
}

func TestAttackDefeatsEnemyAndAdvances(t *testing.T) {
	engine := NewEngine(func(int) int { return 0 })
	p := NewPlayer(42, "Ari")
	p.Attack = 20
	p.Run = DungeonRun{Active: true, Floor: 1, EnemyName: "Cave Rat", EnemyHP: 18, EnemyMaxHP: 18}
	out := engine.Attack(p)
	if out.Player.Run.Active || out.Player.NextFloor != 2 || out.Player.Gold != 37 || out.Player.XP != 15 {
		t.Fatalf("unexpected player after victory: %+v", out.Player)
	}
	if out.Events[1].Type != "enemy_defeated" || out.Events[2].Type != "next_floor" {
		t.Fatalf("unexpected victory events: %+v", out.Events)
	}
}

func TestAttackCounterattackAndDeath(t *testing.T) {
	engine := NewEngine(func(int) int { return 0 })
	p := NewPlayer(42, "Ari")
	p.HP = 1
	p.Run = DungeonRun{Active: true, Floor: 1, EnemyName: "Cave Rat", EnemyHP: 30, EnemyMaxHP: 30}
	out := engine.Attack(p)
	if out.Player.HP != 0 || out.Player.Run.Active || out.Player.NextFloor != 1 {
		t.Fatalf("player should be dead at 0 HP: %+v", out.Player)
	}
	if out.Events[len(out.Events)-1].Type != "player_died" {
		t.Fatalf("expected player_died event, got %+v", out.Events)
	}
}

func TestUsePotionAndRest(t *testing.T) {
	engine := NewEngine(func(int) int { return 0 })
	p := NewPlayer(42, "Ari")
	p.HP = 10
	out := engine.UsePotion(p)
	if out.Player.HP != 25 || out.Player.Potions != 1 || !out.Changed {
		t.Fatalf("unexpected potion result: %+v", out)
	}
	out.Player.HP = 10
	out = engine.Rest(out.Player)
	if out.Player.HP != out.Player.MaxHP || out.Player.Gold != 20 {
		t.Fatalf("unexpected rest result: %+v", out.Player)
	}
}

func TestDeadPlayerMustReviveBeforeStartingDungeon(t *testing.T) {
	engine := NewEngine(func(int) int { return 0 })
	p := NewPlayer(42, "Ari")
	p.HP = 0
	start := engine.StartDungeon(p)
	if start.Changed || start.Player.Run.Active || start.Events[0].Type != "player_dead" {
		t.Fatalf("dead player should not enter dungeon: %+v", start)
	}
	revive := engine.Rest(p)
	if !revive.Changed || revive.Player.HP != 1 || revive.Player.Gold != p.Gold || revive.Events[0].Type != "revived" {
		t.Fatalf("unexpected emergency revive: %+v", revive)
	}
}

func TestPotionCanCauseDeathOnEnemyCounterattack(t *testing.T) {
	engine := NewEngine(func(int) int { return 2 })
	p := NewPlayer(42, "Ari")
	p.HP = 1
	p.Defense = 0
	p.Run = DungeonRun{Active: true, Floor: 50, EnemyName: "Golem", EnemyHP: 1000, EnemyMaxHP: 1000}
	out := engine.UsePotion(p)
	if out.Player.HP != 0 || out.Player.Run.Active || out.Events[len(out.Events)-1].Type != "player_died" {
		t.Fatalf("potion counterattack should be able to kill player: %+v", out)
	}
}

func TestEscapeRewindsOneFloor(t *testing.T) {
	p := NewPlayer(42, "Ari")
	p.NextFloor = 4
	p.Run = DungeonRun{Active: true, Floor: 4, EnemyName: "Crypt Bat", EnemyHP: 30, EnemyMaxHP: 30}
	out := NewEngine(nil).Escape(p)
	if out.Player.Run.Active || out.Player.NextFloor != 3 || out.Events[0].Type != "escaped" {
		t.Fatalf("unexpected escape result: %+v", out)
	}
}
