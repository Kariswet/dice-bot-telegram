package game

import (
	"errors"
	"strings"
)

var ErrPlayerNotFound = errors.New("player not found")

type Player struct {
	TelegramID int64      `json:"telegram_id"`
	Name       string     `json:"name"`
	Level      int        `json:"level"`
	XP         int        `json:"xp"`
	Gold       int        `json:"gold"`
	HP         int        `json:"hp"`
	MaxHP      int        `json:"max_hp"`
	Attack     int        `json:"attack"`
	Defense    int        `json:"defense"`
	Potions    int        `json:"potions"`
	NextFloor  int        `json:"next_floor"`
	Run        DungeonRun `json:"run"`
}

type DungeonRun struct {
	Active     bool   `json:"active"`
	Floor      int    `json:"floor"`
	EnemyName  string `json:"enemy_name,omitempty"`
	EnemyHP    int    `json:"enemy_hp,omitempty"`
	EnemyMaxHP int    `json:"enemy_max_hp,omitempty"`
}

func NewPlayer(id int64, name string) Player {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Adventurer"
	}
	return Player{TelegramID: id, Name: name, Level: 1, Gold: 25, HP: 30, MaxHP: 30, Attack: 7, Defense: 2, Potions: 2, NextFloor: 1}
}
