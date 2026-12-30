package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"dice-bot-telegram/config"
	"dice-bot-telegram/model"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	AccountCollection  = "telegram_dice_users"
	StartingBalance    = int64(5000)
	DailyReward        = int64(2500)
	DailyCooldown      = 24 * time.Hour
	MaximumLoan        = int64(1000000)
	LoanTerm           = 24 * time.Hour
	LoanBlockDuration  = 48 * time.Hour
	ChickenPrice       = int64(300)
	CowPrice           = int64(800)
	SheepPrice         = int64(600)
	DuckPrice          = int64(350)
	GoatPrice          = int64(700)
	ChickenLivePrice   = int64(150)
	CowLivePrice       = int64(400)
	DuckLivePrice      = int64(175)
	GoatLivePrice      = int64(350)
	ChickenMeatRevenue = int64(180)
	CowMeatRevenue     = int64(600)
	DuckMeatRevenue    = int64(220)
	GoatMeatRevenue    = int64(500)
	SheepLivePrice     = int64(300)
	SheepMeatRevenue   = int64(450)
	EggSellPrice       = int64(25)
	MilkSellPrice      = int64(35)
	WoolSellPrice      = int64(30)
	MaximumAnimals     = 1000
	PetProductionRate  = 12 * time.Hour
	MaximumDailyRaids  = 10
	MaximumCropPlants  = 1000
)

const (
	WheatSeedPrice  = int64(30)
	CornSeedPrice   = int64(45)
	CarrotSeedPrice = int64(20)
	WheatSellPrice  = int64(15)
	CornSellPrice   = int64(25)
	CarrotSellPrice = int64(30)
)

var ErrNotRegistered = errors.New("user is not registered")

type WalletService struct {
	collection *mongo.Collection
}

func NewWalletService(mongoManager *config.MongoManager) *WalletService {
	return &WalletService{collection: mongoManager.GetCollection(AccountCollection)}
}

func (s *WalletService) EnsureIndexes(ctx context.Context) error {
	_, err := s.collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "telegram_id", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return fmt.Errorf("create user index: %w", err)
	}
	_, err = s.collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "loan.due_at", Value: 1}, {Key: "loan.warning_sent_at", Value: 1}},
	})
	if err != nil {
		return fmt.Errorf("create overdue loan index: %w", err)
	}
	return nil
}

func (s *WalletService) Register(ctx context.Context, telegramID int64, username, firstName string) (bool, error) {
	now := time.Now().UTC()
	account := model.UserAccount{
		TelegramID:   telegramID,
		Username:     username,
		FirstName:    firstName,
		Balance:      StartingBalance,
		Revision:     1,
		RegisteredAt: now,
		UpdatedAt:    now,
	}
	_, err := s.collection.InsertOne(ctx, account)
	if mongo.IsDuplicateKeyError(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("register user: %w", err)
	}
	return true, nil
}

func (s *WalletService) GetAccount(ctx context.Context, telegramID int64) (model.UserAccount, error) {
	var account model.UserAccount
	err := s.collection.FindOne(ctx, bson.M{"telegram_id": telegramID}).Decode(&account)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return model.UserAccount{}, ErrNotRegistered
	}
	if err != nil {
		return model.UserAccount{}, fmt.Errorf("get user account: %w", err)
	}
	return account, nil
}

func (s *WalletService) GetAccountByUsername(ctx context.Context, username string) (model.UserAccount, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if username == "" {
		return model.UserAccount{}, ErrNotRegistered
	}
	var account model.UserAccount
	pattern := "^" + regexp.QuoteMeta(username) + "$"
	err := s.collection.FindOne(ctx, bson.M{"username": primitive.Regex{Pattern: pattern, Options: "i"}}).Decode(&account)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return model.UserAccount{}, ErrNotRegistered
	}
	if err != nil {
		return model.UserAccount{}, fmt.Errorf("find recipient by username: %w", err)
	}
	return account, nil
}

func (s *WalletService) TransferGold(ctx context.Context, senderID, recipientID, amount int64) (bool, error) {
	if senderID == recipientID || amount <= 0 {
		return false, fmt.Errorf("invalid gold transfer")
	}
	debited, err := s.collection.UpdateOne(ctx,
		bson.M{"telegram_id": senderID, "balance": bson.M{"$gte": amount}},
		bson.M{"$inc": bson.M{"balance": -amount, "revision": 1}, "$set": bson.M{"updated_at": time.Now().UTC()}},
	)
	if err != nil {
		return false, fmt.Errorf("debit gold transfer: %w", err)
	}
	if debited.MatchedCount != 1 {
		return false, nil
	}
	credited, err := s.collection.UpdateOne(ctx,
		bson.M{"telegram_id": recipientID},
		bson.M{"$inc": bson.M{"balance": amount, "revision": 1}, "$set": bson.M{"updated_at": time.Now().UTC()}},
	)
	if err == nil && credited.MatchedCount == 1 {
		return true, nil
	}
	if refundErr := s.refundGold(ctx, senderID, amount); refundErr != nil {
		return false, fmt.Errorf("credit gold transfer failed (%v), refund failed: %w", err, refundErr)
	}
	if err != nil {
		return false, fmt.Errorf("credit gold transfer: %w", err)
	}
	return false, nil
}

func (s *WalletService) refundGold(ctx context.Context, telegramID, amount int64) error {
	_, err := s.collection.UpdateOne(ctx, bson.M{"telegram_id": telegramID}, bson.M{
		"$inc": bson.M{"balance": amount, "revision": 1}, "$set": bson.M{"updated_at": time.Now().UTC()},
	})
	if err != nil {
		return fmt.Errorf("refund gold transfer: %w", err)
	}
	return nil
}

func (s *WalletService) TransferItem(ctx context.Context, senderID, recipientID int64, item string, amount int64) (bool, error) {
	if senderID == recipientID || amount <= 0 {
		return false, fmt.Errorf("invalid item transfer")
	}
	field := map[string]string{"egg": "eggs", "milk": "milk", "wool": "wool", "wheat": "crops.wheat", "corn": "crops.corn", "carrot": "crops.carrot"}[item]
	if field == "" && (item == "radio" || item == "fertilizer") {
		field = "items." + item
	}
	if field == "" {
		return false, fmt.Errorf("unsupported item transfer")
	}
	debited, err := s.collection.UpdateOne(ctx,
		bson.M{"telegram_id": senderID, field: bson.M{"$gte": amount}},
		bson.M{"$inc": bson.M{field: -amount, "revision": 1}, "$set": bson.M{"updated_at": time.Now().UTC()}},
	)
	if err != nil {
		return false, fmt.Errorf("debit item transfer: %w", err)
	}
	if debited.MatchedCount != 1 {
		return false, nil
	}
	credited, err := s.collection.UpdateOne(ctx, bson.M{"telegram_id": recipientID}, bson.M{
		"$inc": bson.M{field: amount, "revision": 1}, "$set": bson.M{"updated_at": time.Now().UTC()},
	})
	if err == nil && credited.MatchedCount == 1 {
		return true, nil
	}
	if refundErr := s.refundItem(ctx, senderID, field, amount); refundErr != nil {
		return false, fmt.Errorf("credit item transfer failed (%v), refund failed: %w", err, refundErr)
	}
	if err != nil {
		return false, fmt.Errorf("credit item transfer: %w", err)
	}
	return false, nil
}

func (s *WalletService) refundItem(ctx context.Context, telegramID int64, field string, amount int64) error {
	_, err := s.collection.UpdateOne(ctx, bson.M{"telegram_id": telegramID}, bson.M{
		"$inc": bson.M{field: amount, "revision": 1}, "$set": bson.M{"updated_at": time.Now().UTC()},
	})
	if err != nil {
		return fmt.Errorf("refund item transfer: %w", err)
	}
	return nil
}

func (s *WalletService) TransferAnimal(ctx context.Context, senderID, recipientID int64, animal string, amount int64) (bool, error) {
	if senderID == recipientID || !supportedAnimal(animal) || amount <= 0 || amount > MaximumAnimals {
		return false, fmt.Errorf("invalid animal transfer")
	}
	for attempt := 0; attempt < 5; attempt++ {
		sender, err := s.GetAccount(ctx, senderID)
		if err != nil {
			return false, err
		}
		senderLots, movedLots, found := splitAnimalLots(sender.PetLots, animal, amount)
		if !found {
			return false, nil
		}
		debited, err := s.collection.UpdateOne(ctx, bson.M{"telegram_id": senderID, "$or": bson.A{
			bson.M{"revision": sender.Revision}, bson.M{"revision": bson.M{"$exists": false}},
		}}, bson.M{"$inc": bson.M{"revision": 1}, "$set": bson.M{"pet_lots": senderLots, "updated_at": time.Now().UTC()}})
		if err != nil {
			return false, fmt.Errorf("debit animal transfer: %w", err)
		}
		if debited.MatchedCount != 1 {
			continue
		}
		credited, err := s.creditAnimals(ctx, recipientID, movedLots)
		if err == nil && credited {
			return true, nil
		}
		if refundErr := s.restoreAnimals(ctx, senderID, movedLots); refundErr != nil {
			return false, fmt.Errorf("credit animal transfer failed (%v), refund failed: %w", err, refundErr)
		}
		if err != nil {
			return false, fmt.Errorf("credit animal transfer: %w", err)
		}
		return false, nil
	}
	return false, fmt.Errorf("transfer animals: sender account changed repeatedly, retry")
}

func splitAnimalLots(lots []model.PetLot, animal string, amount int64) ([]model.PetLot, []model.PetLot, bool) {
	remaining := append([]model.PetLot(nil), lots...)
	moved := make([]model.PetLot, 0)
	left := amount
	for i := range remaining {
		if remaining[i].Type != animal || left == 0 {
			continue
		}
		count := remaining[i].Count
		if count > left {
			count = left
		}
		moved = append(moved, model.PetLot{Type: animal, Count: count, ProductionAt: remaining[i].ProductionAt})
		remaining[i].Count -= count
		left -= count
	}
	if left > 0 {
		return nil, nil, false
	}
	kept := remaining[:0]
	for _, lot := range remaining {
		if lot.Count > 0 {
			kept = append(kept, lot)
		}
	}
	return kept, moved, true
}

func (s *WalletService) creditAnimals(ctx context.Context, telegramID int64, moved []model.PetLot) (bool, error) {
	for attempt := 0; attempt < 5; attempt++ {
		recipient, err := s.GetAccount(ctx, telegramID)
		if err != nil {
			return false, err
		}
		var count int64
		for _, lot := range recipient.PetLots {
			count += lot.Count
		}
		for _, lot := range moved {
			count += lot.Count
		}
		if count > MaximumAnimals {
			return false, nil
		}
		lots := append(append([]model.PetLot(nil), recipient.PetLots...), moved...)
		updated, err := s.collection.UpdateOne(ctx, bson.M{"telegram_id": telegramID, "$or": bson.A{
			bson.M{"revision": recipient.Revision}, bson.M{"revision": bson.M{"$exists": false}},
		}}, bson.M{"$inc": bson.M{"revision": 1}, "$set": bson.M{"pet_lots": lots, "updated_at": time.Now().UTC()}})
		if err != nil {
			return false, fmt.Errorf("credit animal transfer: %w", err)
		}
		if updated.MatchedCount == 1 {
			return true, nil
		}
	}
	return false, fmt.Errorf("credit animal transfer: recipient account changed repeatedly, retry")
}

func (s *WalletService) restoreAnimals(ctx context.Context, telegramID int64, moved []model.PetLot) error {
	for attempt := 0; attempt < 5; attempt++ {
		account, err := s.GetAccount(ctx, telegramID)
		if err != nil {
			return err
		}
		lots := append(append([]model.PetLot(nil), account.PetLots...), moved...)
		updated, err := s.collection.UpdateOne(ctx, bson.M{"telegram_id": telegramID, "$or": bson.A{
			bson.M{"revision": account.Revision}, bson.M{"revision": bson.M{"$exists": false}},
		}}, bson.M{"$inc": bson.M{"revision": 1}, "$set": bson.M{"pet_lots": lots, "updated_at": time.Now().UTC()}})
		if err != nil {
			return err
		}
		if updated.MatchedCount == 1 {
			return nil
		}
	}
	return fmt.Errorf("sender account changed repeatedly while restoring animals")
}

func (s *WalletService) SettleRoll(ctx context.Context, telegramID, bet int64, won bool) (bool, error) {
	netChange := -bet
	stat := "losses"
	if won {
		netChange = bet
		stat = "wins"
	}
	result, err := s.collection.UpdateOne(ctx,
		bson.M{"telegram_id": telegramID, "balance": bson.M{"$gte": bet}},
		bson.M{"$inc": bson.M{"balance": netChange, stat: 1, "revision": 1}, "$set": bson.M{"updated_at": time.Now().UTC()}},
	)
	if err != nil {
		return false, fmt.Errorf("settle dice roll: %w", err)
	}
	return result.MatchedCount == 1, nil
}

type RaidOutcome struct {
	Coins    int64
	Loss     int64
	Products map[string]int64
	Animal   string
}

type RaidResult struct {
	RaidOutcome
	EntryFee   int64
	Balance    int64
	RaidsToday int
}

// RaidDayKey uses the bot's Jakarta calendar day, independent of container timezone.
func RaidDayKey(now time.Time) string {
	return now.UTC().Add(7 * time.Hour).Format("2006-01-02")
}

// SettleRaid charges the entry fee and applies a raid outcome as one optimistic update.
func (s *WalletService) SettleRaid(ctx context.Context, telegramID, entryFee int64, outcome RaidOutcome) (RaidResult, bool, error) {
	if entryFee <= 0 || outcome.Loss < 0 || outcome.Coins < 0 {
		return RaidResult{}, false, fmt.Errorf("invalid raid outcome")
	}
	for attempt := 0; attempt < 5; attempt++ {
		account, err := s.GetAccount(ctx, telegramID)
		if err != nil {
			return RaidResult{}, false, err
		}
		if account.Balance < entryFee+outcome.Loss {
			if account.Balance < entryFee {
				return RaidResult{}, false, nil
			}
			outcome.Loss = account.Balance - entryFee
		}
		day := RaidDayKey(time.Now())
		raidsToday := account.RaidsToday
		if account.RaidDay != day {
			raidsToday = 0
		}
		if raidsToday >= MaximumDailyRaids {
			return RaidResult{}, false, nil
		}
		inc := bson.M{"balance": outcome.Coins - entryFee - outcome.Loss, "revision": 1}
		for product, amount := range outcome.Products {
			if amount <= 0 {
				return RaidResult{}, false, fmt.Errorf("raid item amount must be positive")
			}
			field := map[string]string{"egg": "eggs", "milk": "milk", "wool": "wool"}[product]
			if field != "" {
				inc[field] = amount
			} else if product == "radio" || product == "fertilizer" {
				inc["items."+product] = amount
			} else {
				return RaidResult{}, false, fmt.Errorf("unsupported raid item")
			}
		}
		set := bson.M{"updated_at": time.Now().UTC(), "raid_day": day, "raids_today": raidsToday + 1}
		filter := bson.M{"telegram_id": telegramID, "$or": bson.A{
			bson.M{"revision": account.Revision}, bson.M{"revision": bson.M{"$exists": false}},
		}}
		if outcome.Animal != "" {
			if animalPurchasePrice(outcome.Animal) == 0 {
				return RaidResult{}, false, fmt.Errorf("unsupported raid animal")
			}
			var total int64
			for _, lot := range account.PetLots {
				total += lot.Count
			}
			if total >= MaximumAnimals {
				// Keep the reward useful when the farm has reached its animal limit.
				outcome.Coins += animalSalePrice(outcome.Animal, false)
				inc["balance"] = inc["balance"].(int64) + animalSalePrice(outcome.Animal, false)
				outcome.Animal = ""
			} else {
				lots := append(append([]model.PetLot(nil), account.PetLots...), model.PetLot{
					Type: outcome.Animal, Count: 1, ProductionAt: time.Now().UTC(),
				})
				set["pet_lots"] = lots
			}
		}
		result, err := s.collection.UpdateOne(ctx, filter, bson.M{"$inc": inc, "$set": set})
		if err != nil {
			return RaidResult{}, false, fmt.Errorf("settle raid: %w", err)
		}
		if result.MatchedCount == 1 {
			return RaidResult{RaidOutcome: outcome, EntryFee: entryFee, Balance: account.Balance + inc["balance"].(int64), RaidsToday: raidsToday + 1}, true, nil
		}
	}
	return RaidResult{}, false, fmt.Errorf("settle raid: account changed repeatedly, retry")
}

// UseProductionItem advances every supported animal lot by the item's production boost.
func (s *WalletService) UseProductionItem(ctx context.Context, telegramID int64, item string, amount int64) (bool, int64, error) {
	boostPerItem := time.Duration(0)
	switch item {
	case "radio":
		boostPerItem = 6 * time.Hour
	case "fertilizer":
		boostPerItem = 3 * time.Hour
	default:
		return false, 0, fmt.Errorf("unsupported production item")
	}
	if amount <= 0 || amount > 100 {
		return false, 0, fmt.Errorf("item amount must be between 1 and 100")
	}
	for attempt := 0; attempt < 5; attempt++ {
		account, err := s.GetAccount(ctx, telegramID)
		if err != nil {
			return false, 0, err
		}
		if account.Items[item] < amount {
			return false, 0, nil
		}
		lots := append([]model.PetLot(nil), account.PetLots...)
		var animals int64
		for i := range lots {
			if supportedAnimal(lots[i].Type) {
				animals += lots[i].Count
				lots[i].ProductionAt = lots[i].ProductionAt.Add(-boostPerItem * time.Duration(amount))
			}
		}
		cropLots := append([]model.CropLot(nil), account.CropLots...)
		var crops int64
		for i := range cropLots {
			crops += cropLots[i].Count
			cropLots[i].ReadyAt = cropLots[i].ReadyAt.Add(-boostPerItem * time.Duration(amount))
		}
		if animals+crops == 0 {
			return false, 0, nil
		}
		now := time.Now().UTC()
		result, err := s.collection.UpdateOne(ctx,
			bson.M{"telegram_id": telegramID, "items." + item: bson.M{"$gte": amount}, "$or": bson.A{
				bson.M{"revision": account.Revision}, bson.M{"revision": bson.M{"$exists": false}},
			}},
			bson.M{
				"$inc": bson.M{"items." + item: -amount, "revision": 1},
				"$set": bson.M{"pet_lots": lots, "crop_lots": cropLots, "updated_at": now},
			},
		)
		if err != nil {
			return false, 0, fmt.Errorf("use production item: %w", err)
		}
		if result.MatchedCount == 1 {
			return true, animals + crops, nil
		}
	}
	return false, 0, fmt.Errorf("use production item: account changed repeatedly, retry")
}

const GiftReward = int64(10000)

// ClaimGift grants the one-time account gift using a conditional update.
func (s *WalletService) ClaimGift(ctx context.Context, telegramID int64) (bool, int64, error) {
	var account model.UserAccount
	result := s.collection.FindOneAndUpdate(ctx,
		bson.M{"telegram_id": telegramID, "gift_claimed": bson.M{"$ne": true}},
		bson.M{
			"$inc": bson.M{"balance": GiftReward, "revision": 1},
			"$set": bson.M{"gift_claimed": true, "updated_at": time.Now().UTC()},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	)
	if errors.Is(result.Err(), mongo.ErrNoDocuments) {
		if _, err := s.GetAccount(ctx, telegramID); err != nil {
			return false, 0, err
		}
		return false, 0, nil
	}
	if result.Err() != nil {
		return false, 0, fmt.Errorf("claim gift: %w", result.Err())
	}
	if err := result.Decode(&account); err != nil {
		return false, 0, fmt.Errorf("decode claimed gift account: %w", err)
	}
	return true, account.Balance, nil
}

func (s *WalletService) ClaimDaily(ctx context.Context, telegramID int64) (bool, error) {
	now := time.Now().UTC()
	eligibleSince := now.Add(-DailyCooldown)
	result := s.collection.FindOneAndUpdate(ctx,
		bson.M{
			"telegram_id": telegramID,
			"$or": bson.A{
				bson.M{"daily_claimed_at": bson.M{"$lte": eligibleSince}},
				bson.M{"daily_claimed_at": bson.M{"$exists": false}},
			},
		},
		bson.M{
			"$inc": bson.M{"balance": DailyReward, "revision": 1},
			"$set": bson.M{"daily_claimed_at": now, "updated_at": now},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	)
	if errors.Is(result.Err(), mongo.ErrNoDocuments) {
		_, err := s.GetAccount(ctx, telegramID)
		if err != nil {
			return false, err
		}
		return false, nil
	}
	if result.Err() != nil {
		return false, fmt.Errorf("claim daily reward: %w", result.Err())
	}
	return true, nil
}

func (s *WalletService) Borrow(ctx context.Context, telegramID, amount, chatID, threadID int64) (bool, error) {
	if amount <= 0 || amount > MaximumLoan {
		return false, fmt.Errorf("loan amount must be between 1 and %d", MaximumLoan)
	}
	now := time.Now().UTC()
	loan := model.Loan{
		Amount:     amount,
		Remaining:  amount,
		BorrowedAt: now,
		DueAt:      now.Add(LoanTerm),
		ChatID:     chatID,
		ThreadID:   threadID,
	}
	result, err := s.collection.UpdateOne(ctx,
		bson.M{
			"telegram_id": telegramID,
			"$and": bson.A{
				bson.M{"$or": bson.A{
					bson.M{"loan": nil},
					bson.M{"loan.remaining": bson.M{"$lte": 0}},
				}},
				bson.M{"$or": bson.A{
					bson.M{"borrow_blocked_until": bson.M{"$lte": now}},
					bson.M{"borrow_blocked_until": bson.M{"$exists": false}},
				}},
			},
		},
		bson.M{
			"$inc": bson.M{"balance": amount, "revision": 1},
			"$set": bson.M{"loan": loan, "updated_at": now},
		},
	)
	if err != nil {
		return false, fmt.Errorf("create loan: %w", err)
	}
	return result.MatchedCount == 1, nil
}

func (s *WalletService) Repay(ctx context.Context, telegramID, amount int64) (bool, error) {
	if amount <= 0 {
		return false, fmt.Errorf("repayment must be positive")
	}
	account, err := s.GetAccount(ctx, telegramID)
	if err != nil {
		return false, err
	}
	if account.Loan == nil || amount > account.Loan.Remaining {
		return false, nil
	}
	filter := bson.M{
		"telegram_id":    telegramID,
		"balance":        bson.M{"$gte": amount},
		"loan.remaining": account.Loan.Remaining,
	}
	update := bson.M{
		"$inc": bson.M{"balance": -amount, "loan.remaining": -amount, "revision": 1},
		"$set": bson.M{"updated_at": time.Now().UTC()},
	}
	if amount == account.Loan.Remaining {
		delete(update, "$inc")
		update["$inc"] = bson.M{"balance": -amount, "revision": 1}
		update["$unset"] = bson.M{"loan": ""}
	}
	result, err := s.collection.UpdateOne(ctx, filter, update)
	if err != nil {
		return false, fmt.Errorf("repay loan: %w", err)
	}
	return result.MatchedCount == 1, nil
}

type LoanReminder struct {
	TelegramID int64
	FirstName  string
	ChatID     int64
	ThreadID   int64
	Remaining  int64
}

func (s *WalletService) FindOverdueLoans(ctx context.Context, now time.Time) ([]LoanReminder, error) {
	cursor, err := s.collection.Find(ctx, bson.M{
		"loan.remaining":       bson.M{"$gt": 0},
		"loan.due_at":          bson.M{"$lte": now},
		"loan.warning_sent_at": bson.M{"$exists": false},
	}, options.Find().SetLimit(200))
	if err != nil {
		return nil, fmt.Errorf("find overdue loans: %w", err)
	}
	defer cursor.Close(ctx)

	var due []model.UserAccount
	if err := cursor.All(ctx, &due); err != nil {
		return nil, fmt.Errorf("decode overdue loans: %w", err)
	}
	reminders := make([]LoanReminder, 0, len(due))
	for _, account := range due {
		if account.Loan == nil {
			continue
		}
		reminders = append(reminders, LoanReminder{
			TelegramID: account.TelegramID,
			FirstName:  account.FirstName,
			ChatID:     account.Loan.ChatID,
			ThreadID:   account.Loan.ThreadID,
			Remaining:  account.Loan.Remaining,
		})
	}
	return reminders, nil
}

func (s *WalletService) MarkLoanWarningSent(ctx context.Context, reminder LoanReminder, now time.Time) (bool, error) {
	result, err := s.collection.UpdateOne(ctx,
		bson.M{
			"telegram_id":          reminder.TelegramID,
			"loan.remaining":       reminder.Remaining,
			"loan.due_at":          bson.M{"$lte": now},
			"loan.warning_sent_at": bson.M{"$exists": false},
		},
		bson.M{
			"$set": bson.M{"loan.warning_sent_at": now, "borrow_blocked_until": now.Add(LoanBlockDuration), "updated_at": now},
			"$inc": bson.M{"revision": 1},
		},
	)
	if err != nil {
		return false, fmt.Errorf("mark overdue loan warning: %w", err)
	}
	return result.ModifiedCount == 1, nil
}

func (s *WalletService) BuyAnimal(ctx context.Context, telegramID int64, animal string, amount int64) (bool, error) {
	price := animalPurchasePrice(animal)
	if price == 0 || amount <= 0 || amount > MaximumAnimals {
		return false, fmt.Errorf("unsupported animal type")
	}
	now := time.Now().UTC()
	for attempt := 0; attempt < 5; attempt++ {
		account, err := s.GetAccount(ctx, telegramID)
		if err != nil {
			return false, err
		}
		var total int64
		for _, lot := range account.PetLots {
			total += lot.Count
		}
		cost := price * amount
		if total+amount > MaximumAnimals || account.Balance < cost {
			return false, nil
		}
		lots := append(append([]model.PetLot(nil), account.PetLots...), model.PetLot{Type: animal, Count: amount, ProductionAt: now})
		result, err := s.collection.UpdateOne(ctx,
			bson.M{"telegram_id": telegramID, "balance": bson.M{"$gte": cost}, "$or": bson.A{
				bson.M{"revision": account.Revision}, bson.M{"revision": bson.M{"$exists": false}},
			}},
			bson.M{"$inc": bson.M{"balance": -cost, "revision": 1}, "$set": bson.M{"pet_lots": lots, "updated_at": now}},
		)
		if err != nil {
			return false, fmt.Errorf("buy animal: %w", err)
		}
		if result.MatchedCount == 1 {
			return true, nil
		}
	}
	return false, fmt.Errorf("buy animal: account changed repeatedly, retry")
}

func (s *WalletService) PlantCrop(ctx context.Context, telegramID int64, crop string, amount int64) (bool, error) {
	price := cropSeedPrice(crop)
	if price == 0 || amount <= 0 || amount > 100 {
		return false, fmt.Errorf("invalid crop planting")
	}
	for attempt := 0; attempt < 5; attempt++ {
		account, err := s.GetAccount(ctx, telegramID)
		if err != nil {
			return false, err
		}
		var planted int64
		for _, lot := range account.CropLots {
			planted += lot.Count
		}
		cost := price * amount
		if planted+amount > MaximumCropPlants || account.Balance < cost {
			return false, nil
		}
		lots := append(append([]model.CropLot(nil), account.CropLots...), model.CropLot{
			Type: crop, Count: amount, ReadyAt: time.Now().UTC().Add(cropGrowthTime(crop)),
		})
		updated, err := s.collection.UpdateOne(ctx, bson.M{"telegram_id": telegramID, "balance": bson.M{"$gte": cost}, "$or": bson.A{
			bson.M{"revision": account.Revision}, bson.M{"revision": bson.M{"$exists": false}},
		}}, bson.M{
			"$inc": bson.M{"balance": -cost, "revision": 1},
			"$set": bson.M{"crop_lots": lots, "updated_at": time.Now().UTC()},
		})
		if err != nil {
			return false, fmt.Errorf("plant crop: %w", err)
		}
		if updated.MatchedCount == 1 {
			return true, nil
		}
	}
	return false, fmt.Errorf("plant crop: account changed repeatedly, retry")
}

func cropSeedPrice(crop string) int64 {
	switch crop {
	case "wheat":
		return WheatSeedPrice
	case "corn":
		return CornSeedPrice
	case "carrot":
		return CarrotSeedPrice
	default:
		return 0
	}
}

func cropGrowthTime(crop string) time.Duration {
	switch crop {
	case "wheat":
		return 12 * time.Hour
	case "corn":
		return 18 * time.Hour
	case "carrot":
		return 8 * time.Hour
	default:
		return 0
	}
}

func cropYield(crop string) int64 {
	switch crop {
	case "wheat":
		return 3
	case "corn", "carrot":
		return 2
	default:
		return 0
	}
}

type PetProduction struct {
	EggsProduced  int64
	MilkProduced  int64
	WoolProduced  int64
	EggsTotal     int64
	MilkTotal     int64
	WoolTotal     int64
	CropsProduced map[string]int64
	CropsTotal    map[string]int64
}

func (s *WalletService) CollectPetProduction(ctx context.Context, telegramID int64) (PetProduction, error) {
	for attempt := 0; attempt < 5; attempt++ {
		account, err := s.GetAccount(ctx, telegramID)
		if err != nil {
			return PetProduction{}, err
		}
		now := time.Now().UTC()
		eggs, milk, wool, updatedLots := calculatePetProduction(account.PetLots, now)
		crops, updatedCropLots := calculateCropProduction(account.CropLots, now)
		if eggs == 0 && milk == 0 && wool == 0 && len(crops) == 0 {
			return PetProduction{EggsTotal: account.Eggs, MilkTotal: account.Milk, WoolTotal: account.Wool, CropsTotal: copyCounts(account.Crops)}, nil
		}
		inc := bson.M{"eggs": eggs, "milk": milk, "wool": wool, "revision": 1}
		for crop, quantity := range crops {
			inc["crops."+crop] = quantity
		}
		result, err := s.collection.UpdateOne(ctx,
			bson.M{
				"telegram_id": telegramID,
				"$or": bson.A{
					bson.M{"revision": account.Revision},
					bson.M{"revision": bson.M{"$exists": false}},
				},
			},
			bson.M{"$inc": inc, "$set": bson.M{"pet_lots": updatedLots, "crop_lots": updatedCropLots, "updated_at": now}},
		)
		if err != nil {
			return PetProduction{}, fmt.Errorf("collect pet production: %w", err)
		}
		if result.MatchedCount == 1 {
			cropTotals := copyCounts(account.Crops)
			for crop, quantity := range crops {
				cropTotals[crop] += quantity
			}
			return PetProduction{EggsProduced: eggs, MilkProduced: milk, WoolProduced: wool, EggsTotal: account.Eggs + eggs, MilkTotal: account.Milk + milk, WoolTotal: account.Wool + wool, CropsProduced: crops, CropsTotal: cropTotals}, nil
		}
	}
	return PetProduction{}, fmt.Errorf("collect pet production: account changed repeatedly, retry")
}

func calculateCropProduction(lots []model.CropLot, now time.Time) (map[string]int64, []model.CropLot) {
	produced := make(map[string]int64)
	remaining := make([]model.CropLot, 0, len(lots))
	for _, lot := range lots {
		if lot.Count <= 0 || cropYield(lot.Type) == 0 || now.Before(lot.ReadyAt) {
			if lot.Count > 0 {
				remaining = append(remaining, lot)
			}
			continue
		}
		produced[lot.Type] += lot.Count * cropYield(lot.Type)
	}
	return produced, remaining
}

func copyCounts(counts map[string]int64) map[string]int64 {
	copy := make(map[string]int64, len(counts))
	for key, value := range counts {
		copy[key] = value
	}
	return copy
}

func calculatePetProduction(lots []model.PetLot, now time.Time) (int64, int64, int64, []model.PetLot) {
	updated := append([]model.PetLot(nil), lots...)
	var eggs, milk, wool int64
	for i := range updated {
		lot := &updated[i]
		if lot.Count <= 0 || now.Before(lot.ProductionAt) || !supportedAnimal(lot.Type) {
			continue
		}
		cycles := int64(now.Sub(lot.ProductionAt) / PetProductionRate)
		if cycles == 0 {
			continue
		}
		if lot.Type == "chicken" || lot.Type == "duck" {
			eggs += cycles * lot.Count
		} else if lot.Type == "cow" || lot.Type == "goat" {
			milk += cycles * lot.Count
		} else {
			wool += cycles * lot.Count
		}
		lot.ProductionAt = lot.ProductionAt.Add(time.Duration(cycles) * PetProductionRate)
	}
	return eggs, milk, wool, updated
}

func (s *WalletService) SellResource(ctx context.Context, telegramID int64, product string, amount int64) (bool, error) {
	if amount <= 0 || amount > 1_000_000_000 {
		return false, fmt.Errorf("resource amount must be between 1 and 1000000000")
	}
	field, price := "", int64(0)
	switch product {
	case "egg":
		field, price = "eggs", EggSellPrice
	case "milk":
		field, price = "milk", MilkSellPrice
	case "wool":
		field, price = "wool", WoolSellPrice
	case "wheat":
		field, price = "crops.wheat", WheatSellPrice
	case "corn":
		field, price = "crops.corn", CornSellPrice
	case "carrot":
		field, price = "crops.carrot", CarrotSellPrice
	default:
		return false, fmt.Errorf("unsupported resource type")
	}
	result, err := s.collection.UpdateOne(ctx,
		bson.M{"telegram_id": telegramID, field: bson.M{"$gte": amount}},
		bson.M{
			"$inc": bson.M{field: -amount, "balance": amount * price, "revision": 1},
			"$set": bson.M{"updated_at": time.Now().UTC()},
		},
	)
	if err != nil {
		return false, fmt.Errorf("sell resource: %w", err)
	}
	return result.MatchedCount == 1, nil
}

func (s *WalletService) SellAnimals(ctx context.Context, telegramID int64, animal string, amount int64, meat bool) (bool, int64, error) {
	unitPrice := animalSalePrice(animal, meat)
	if unitPrice == 0 || amount <= 0 || amount > MaximumAnimals {
		return false, 0, fmt.Errorf("invalid animal sale")
	}
	for attempt := 0; attempt < 5; attempt++ {
		account, err := s.GetAccount(ctx, telegramID)
		if err != nil {
			return false, 0, err
		}
		remaining := make([]model.PetLot, 0, len(account.PetLots))
		leftToSell := amount
		for _, lot := range account.PetLots {
			if lot.Type == animal && leftToSell > 0 {
				sold := lot.Count
				if sold > leftToSell {
					sold = leftToSell
				}
				lot.Count -= sold
				leftToSell -= sold
			}
			if lot.Count > 0 {
				remaining = append(remaining, lot)
			}
		}
		if leftToSell > 0 {
			return false, 0, nil
		}
		revenue := amount * unitPrice
		result, err := s.collection.UpdateOne(ctx,
			bson.M{
				"telegram_id": telegramID,
				"$or": bson.A{
					bson.M{"revision": account.Revision},
					bson.M{"revision": bson.M{"$exists": false}},
				},
			},
			bson.M{
				"$inc": bson.M{"balance": revenue, "revision": 1},
				"$set": bson.M{"pet_lots": remaining, "updated_at": time.Now().UTC()},
			},
		)
		if err != nil {
			return false, 0, fmt.Errorf("sell animals: %w", err)
		}
		if result.MatchedCount == 1 {
			return true, revenue, nil
		}
	}
	return false, 0, fmt.Errorf("sell animals: account changed repeatedly, retry")
}

func animalPurchasePrice(animal string) int64 {
	switch animal {
	case "chicken":
		return ChickenPrice
	case "cow":
		return CowPrice
	case "sheep":
		return SheepPrice
	case "duck":
		return DuckPrice
	case "goat":
		return GoatPrice
	default:
		return 0
	}
}

func animalSalePrice(animal string, meat bool) int64 {
	if meat {
		switch animal {
		case "chicken":
			return ChickenMeatRevenue
		case "cow":
			return CowMeatRevenue
		case "sheep":
			return SheepMeatRevenue
		case "duck":
			return DuckMeatRevenue
		case "goat":
			return GoatMeatRevenue
		}
		return 0
	}
	switch animal {
	case "chicken":
		return ChickenLivePrice
	case "cow":
		return CowLivePrice
	case "sheep":
		return SheepLivePrice
	case "duck":
		return DuckLivePrice
	case "goat":
		return GoatLivePrice
	default:
		return 0
	}
}
