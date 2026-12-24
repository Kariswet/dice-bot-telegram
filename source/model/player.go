package model

type Player struct {
	TelegramID int64      `bson:"telegram_id" json:"telegram_id"`
	Name       string     `bson:"name" json:"name"`
	Level      int        `bson:"level" json:"level"`
	XP         int        `bson:"xp" json:"xp"`
	Gold       int        `bson:"gold" json:"gold"`
	HP         int        `bson:"hp" json:"hp"`
	MaxHP      int        `bson:"max_hp" json:"max_hp"`
	Attack     int        `bson:"attack" json:"attack"`
	Defense    int        `bson:"defense" json:"defense"`
	Potions    int        `bson:"potions" json:"potions"`
	NextFloor  int        `bson:"next_floor" json:"next_floor"`
	Run        DungeonRun `bson:"run" json:"run"`
}

type DungeonRun struct {
	Active     bool   `bson:"active" json:"active"`
	Floor      int    `bson:"floor" json:"floor"`
	EnemyName  string `bson:"enemy_name,omitempty" json:"enemy_name,omitempty"`
	EnemyHP    int    `bson:"enemy_hp,omitempty" json:"enemy_hp,omitempty"`
	EnemyMaxHP int    `bson:"enemy_max_hp,omitempty" json:"enemy_max_hp,omitempty"`
}
