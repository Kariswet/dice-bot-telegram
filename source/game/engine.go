package game

import (
	"math/rand"
)

type Event struct {
	Type       string `json:"type"`
	Name       string `json:"name,omitempty"`
	Floor      int    `json:"floor,omitempty"`
	Damage     int    `json:"damage,omitempty"`
	HP         int    `json:"hp,omitempty"`
	MaxHP      int    `json:"max_hp,omitempty"`
	EnemyHP    int    `json:"enemy_hp,omitempty"`
	EnemyMaxHP int    `json:"enemy_max_hp,omitempty"`
	XP         int    `json:"xp,omitempty"`
	Gold       int    `json:"gold,omitempty"`
	Level      int    `json:"level,omitempty"`
	Potions    int    `json:"potions,omitempty"`
}

type Outcome struct {
	Player  Player  `json:"player"`
	Events  []Event `json:"events"`
	Changed bool    `json:"-"`
}

type Engine struct{ intn func(int) int }

func NewEngine(intn func(int) int) *Engine {
	if intn == nil {
		intn = rand.Intn
	}
	return &Engine{intn: intn}
}

func (e *Engine) StartDungeon(p Player) Outcome {
	if p.Run.Active {
		return Outcome{Player: p, Events: []Event{{Type: "run_active", Name: p.Run.EnemyName, Floor: p.Run.Floor, HP: p.Run.EnemyHP, MaxHP: p.Run.EnemyMaxHP}}}
	}
	if p.HP <= 0 {
		return Outcome{Player: p, Events: []Event{{Type: "player_dead", HP: 0}}}
	}
	floor := p.NextFloor
	if floor < 1 {
		floor = 1
	}
	name, hp := enemyForFloor(floor)
	p.Run = DungeonRun{Active: true, Floor: floor, EnemyName: name, EnemyHP: hp, EnemyMaxHP: hp}
	return Outcome{Player: p, Changed: true, Events: []Event{{Type: "dungeon_entered", Name: name, Floor: floor, HP: hp, MaxHP: hp}}}
}

func (e *Engine) Attack(p Player) Outcome {
	if !p.Run.Active {
		return Outcome{Player: p, Events: []Event{{Type: "no_dungeon"}}}
	}
	damage := p.Attack + e.intn(4)
	p.Run.EnemyHP -= damage
	events := []Event{{Type: "attack_hit", Name: p.Run.EnemyName, Damage: damage, HP: max(0, p.Run.EnemyHP), MaxHP: p.Run.EnemyMaxHP}}
	if p.Run.EnemyHP <= 0 {
		gold := 8 + p.Run.Floor*4
		xp := 10 + p.Run.Floor*5
		p.Gold += gold
		p.XP += xp
		events = append(events, Event{Type: "enemy_defeated", Name: p.Run.EnemyName, Floor: p.Run.Floor, XP: xp, Gold: gold})
		p.Run = DungeonRun{}
		p.NextFloor++
		for p.XP >= p.Level*30 {
			p.XP -= p.Level * 30
			p.Level++
			p.MaxHP += 5
			p.Attack++
			p.Defense++
			p.HP = p.MaxHP
			events = append(events, Event{Type: "level_up", Level: p.Level})
		}
		events = append(events, Event{Type: "next_floor", Floor: p.NextFloor})
	} else {
		incoming := max(1, enemyAttack(p.Run.Floor, e.intn)-p.Defense)
		p.HP -= incoming
		events = append(events, Event{Type: "enemy_counter", Name: p.Run.EnemyName, Damage: incoming, HP: max(0, p.HP), MaxHP: p.MaxHP, EnemyHP: p.Run.EnemyHP, EnemyMaxHP: p.Run.EnemyMaxHP})
		if p.HP <= 0 {
			p.HP = 0
			p.Run = DungeonRun{}
			p.NextFloor = max(1, p.NextFloor-1)
			events = append(events, Event{Type: "player_died", Floor: p.NextFloor, HP: p.HP})
		}
	}
	return Outcome{Player: p, Events: events, Changed: true}
}

func (e *Engine) UsePotion(p Player) Outcome {
	if p.Potions < 1 {
		return Outcome{Player: p, Events: []Event{{Type: "no_potion"}}}
	}
	if p.HP >= p.MaxHP {
		return Outcome{Player: p, Events: []Event{{Type: "full_hp"}}}
	}
	heal := min(15, p.MaxHP-p.HP)
	p.HP += heal
	p.Potions--
	events := []Event{{Type: "potion_used", Damage: heal, HP: p.HP, MaxHP: p.MaxHP, Potions: p.Potions}}
	if p.Run.Active {
		incoming := max(1, enemyAttack(p.Run.Floor, e.intn)-p.Defense)
		p.HP -= incoming
		events = append(events, Event{Type: "enemy_counter", Name: p.Run.EnemyName, Damage: incoming, HP: max(0, p.HP), MaxHP: p.MaxHP, EnemyHP: p.Run.EnemyHP, EnemyMaxHP: p.Run.EnemyMaxHP})
		if p.HP <= 0 {
			p.HP = 0
			p.Run = DungeonRun{}
			p.NextFloor = max(1, p.NextFloor-1)
			events = append(events, Event{Type: "player_died", Floor: p.NextFloor, HP: p.HP})
		}
	}
	return Outcome{Player: p, Events: events, Changed: true}
}

func (e *Engine) Escape(p Player) Outcome {
	if !p.Run.Active {
		return Outcome{Player: p, Events: []Event{{Type: "not_in_dungeon"}}}
	}
	p.Run = DungeonRun{}
	p.NextFloor = max(1, p.NextFloor-1)
	return Outcome{Player: p, Changed: true, Events: []Event{{Type: "escaped", Floor: p.NextFloor}}}
}

func (e *Engine) Rest(p Player) Outcome {
	if p.Run.Active {
		return Outcome{Player: p, Events: []Event{{Type: "cannot_rest_in_dungeon"}}}
	}
	if p.HP <= 0 {
		p.HP = 1
		return Outcome{Player: p, Changed: true, Events: []Event{{Type: "revived", HP: p.HP, MaxHP: p.MaxHP}}}
	}
	if p.HP >= p.MaxHP {
		return Outcome{Player: p, Events: []Event{{Type: "full_hp"}}}
	}
	if p.Gold < 5 {
		return Outcome{Player: p, Events: []Event{{Type: "not_enough_gold"}}}
	}
	p.Gold -= 5
	p.HP = p.MaxHP
	return Outcome{Player: p, Changed: true, Events: []Event{{Type: "rested", HP: p.HP, MaxHP: p.MaxHP, Gold: 5}}}
}

func enemyForFloor(floor int) (string, int) {
	base := []string{"Cave Rat", "Moss Slime", "Goblin Scout", "Crypt Bat", "Stone Golem"}
	name := base[(floor-1)%len(base)]
	tier := (floor - 1) / len(base)
	return name, 14 + floor*4 + tier*4
}
func enemyAttack(floor int, intn func(int) int) int { return 3 + floor/2 + intn(3) }
