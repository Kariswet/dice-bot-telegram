package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type UserAccount struct {
	ID                 primitive.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`
	TelegramID         int64              `bson:"telegram_id" json:"telegram_id"`
	Username           string             `bson:"username,omitempty" json:"username,omitempty"`
	FirstName          string             `bson:"first_name" json:"first_name"`
	Balance            int64              `bson:"balance" json:"balance"`
	Wins               int64              `bson:"wins" json:"wins"`
	Losses             int64              `bson:"losses" json:"losses"`
	Eggs               int64              `bson:"eggs,omitempty" json:"eggs,omitempty"`
	Milk               int64              `bson:"milk,omitempty" json:"milk,omitempty"`
	Wool               int64              `bson:"wool,omitempty" json:"wool,omitempty"`
	Items              map[string]int64   `bson:"items,omitempty" json:"items,omitempty"`
	PetLots            []PetLot           `bson:"pet_lots,omitempty" json:"pet_lots,omitempty"`
	CropLots           []CropLot          `bson:"crop_lots,omitempty" json:"crop_lots,omitempty"`
	Crops              map[string]int64   `bson:"crops,omitempty" json:"crops,omitempty"`
	Loan               *Loan              `bson:"loan,omitempty" json:"loan,omitempty"`
	BorrowBlockedUntil time.Time          `bson:"borrow_blocked_until,omitempty" json:"borrow_blocked_until,omitempty"`
	Revision           int64              `bson:"revision" json:"revision"`
	DailyClaimedAt     time.Time          `bson:"daily_claimed_at,omitempty" json:"daily_claimed_at,omitempty"`
	GiftClaimed        bool               `bson:"gift_claimed,omitempty" json:"gift_claimed,omitempty"`
	RaidDay            string             `bson:"raid_day,omitempty" json:"raid_day,omitempty"`
	RaidsToday         int                `bson:"raids_today,omitempty" json:"raids_today,omitempty"`
	RegisteredAt       time.Time          `bson:"registered_at" json:"registered_at"`
	UpdatedAt          time.Time          `bson:"updated_at" json:"updated_at"`
}

type Loan struct {
	Amount        int64      `bson:"amount" json:"amount"`
	Remaining     int64      `bson:"remaining" json:"remaining"`
	BorrowedAt    time.Time  `bson:"borrowed_at" json:"borrowed_at"`
	DueAt         time.Time  `bson:"due_at" json:"due_at"`
	WarningSentAt *time.Time `bson:"warning_sent_at,omitempty" json:"warning_sent_at,omitempty"`
	ChatID        int64      `bson:"chat_id" json:"chat_id"`
	ThreadID      int64      `bson:"thread_id,omitempty" json:"thread_id,omitempty"`
}

type PetLot struct {
	Type         string    `bson:"type" json:"type"`
	Count        int64     `bson:"count" json:"count"`
	ProductionAt time.Time `bson:"production_at" json:"production_at"`
}

type CropLot struct {
	Type    string    `bson:"type" json:"type"`
	Count   int64     `bson:"count" json:"count"`
	ReadyAt time.Time `bson:"ready_at" json:"ready_at"`
}
