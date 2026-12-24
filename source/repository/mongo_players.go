package repository

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"rpg-crawler/game"
	"rpg-crawler/model"
)

type MongoPlayers struct{ collection *mongo.Collection }

func NewMongoPlayers(db *mongo.Database) *MongoPlayers {
	return &MongoPlayers{collection: db.Collection("rpg_players")}
}

func (r *MongoPlayers) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "telegram_id", Value: 1}}, Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return fmt.Errorf("create player index: %w", err)
	}
	return nil
}

func (r *MongoPlayers) Create(ctx context.Context, p game.Player) (bool, error) {
	_, err := r.collection.InsertOne(ctx, toModel(p))
	if mongo.IsDuplicateKeyError(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("create player: %w", err)
	}
	return true, nil
}

func (r *MongoPlayers) Get(ctx context.Context, id int64) (game.Player, error) {
	var stored model.Player
	err := r.collection.FindOne(ctx, bson.M{"telegram_id": id}).Decode(&stored)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return game.Player{}, game.ErrPlayerNotFound
	}
	if err != nil {
		return game.Player{}, fmt.Errorf("get player: %w", err)
	}
	return toGame(stored), nil
}

func (r *MongoPlayers) Save(ctx context.Context, p game.Player) error {
	_, err := r.collection.ReplaceOne(ctx, bson.M{"telegram_id": p.TelegramID}, toModel(p))
	if err != nil {
		return fmt.Errorf("save player: %w", err)
	}
	return nil
}

func toModel(p game.Player) model.Player {
	return model.Player{
		TelegramID: p.TelegramID, Name: p.Name, Level: p.Level, XP: p.XP, Gold: p.Gold,
		HP: p.HP, MaxHP: p.MaxHP, Attack: p.Attack, Defense: p.Defense, Potions: p.Potions,
		NextFloor: p.NextFloor,
		Run:       model.DungeonRun{Active: p.Run.Active, Floor: p.Run.Floor, EnemyName: p.Run.EnemyName, EnemyHP: p.Run.EnemyHP, EnemyMaxHP: p.Run.EnemyMaxHP},
	}
}

func toGame(p model.Player) game.Player {
	return game.Player{
		TelegramID: p.TelegramID, Name: p.Name, Level: p.Level, XP: p.XP, Gold: p.Gold,
		HP: p.HP, MaxHP: p.MaxHP, Attack: p.Attack, Defense: p.Defense, Potions: p.Potions,
		NextFloor: p.NextFloor,
		Run:       game.DungeonRun{Active: p.Run.Active, Floor: p.Run.Floor, EnemyName: p.Run.EnemyName, EnemyHP: p.Run.EnemyHP, EnemyMaxHP: p.Run.EnemyMaxHP},
	}
}
