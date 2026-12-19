package controller

import (
	"context"
	"fmt"
	"log"
	"time"

	"dice-bot-telegram/service"
)

type TelegramController struct {
	telegram *service.TelegramService
	wallet   *service.WalletService
}

func NewTelegramController(token string, wallet *service.WalletService) *TelegramController {
	return &TelegramController{
		telegram: service.NewTelegramService(token),
		wallet:   wallet,
	}
}

func (c *TelegramController) Run(ctx context.Context) error {
	go c.runLoanReminders(ctx)
	var offset int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		updates, err := c.telegram.GetUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("Telegram getUpdates failed: %v", err)
			if !wait(ctx, 3*time.Second) {
				return ctx.Err()
			}
			continue
		}
		for _, update := range updates {
			if update.UpdateID >= offset {
				offset = update.UpdateID + 1
			}
			if err := c.handleUpdate(ctx, update); err != nil {
				log.Printf("handle Telegram update %d: %v", update.UpdateID, err)
			}
		}
	}
}

func (c *TelegramController) handleUpdate(ctx context.Context, update service.Update) error {
	message := update.Message
	if message == nil || message.From == nil || message.From.IsBot {
		return nil
	}
	cmd, ok := service.ParseCommand(message.Text)
	if !ok {
		return nil
	}
	switch cmd.Name {
	case "help":
		return c.sendUserMessage(ctx, message, helpText)
	case "register":
		return c.register(ctx, message)
	case "balance":
		return c.balance(ctx, message)
	case "daily":
		return c.daily(ctx, message)
	case "pinjam":
		return c.borrow(ctx, message, cmd.Amount)
	case "hutang":
		return c.debt(ctx, message)
	case "bayar":
		return c.repay(ctx, message, cmd)
	case "pet":
		return c.pet(ctx, message, cmd)
	case "panen":
		return c.harvest(ctx, message)
	case "jual":
		if cmd.Animal != "" {
			return c.sellAnimal(ctx, message, cmd)
		}
		return c.sellResource(ctx, message, cmd)
	case "dice", "roll", "all":
		return c.roll(ctx, message, cmd)
	default:
		return nil
	}
}

func (c *TelegramController) borrow(ctx context.Context, message *service.Message, amount int64) error {
	if amount > service.MaximumLoan {
		return c.sendUserMessage(ctx, message, fmt.Sprintf("Pinjaman maksimal %d koin.", service.MaximumLoan))
	}
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	if account.Loan != nil && account.Loan.Remaining > 0 {
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("Kamu masih memiliki hutang %d koin. Cek /hutang dan lunasi dengan /bayar.", account.Loan.Remaining))
	}
	if time.Now().Before(account.BorrowBlockedUntil) {
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("Kamu belum bisa meminjam lagi. Coba setelah %s.", account.BorrowBlockedUntil.Format("02 Jan 2006 15:04 UTC")))
	}
	created, err := c.wallet.Borrow(ctx, message.From.ID, amount, message.Chat.ID, message.MessageThreadID)
	if err != nil {
		return err
	}
	if !created {
		return c.sendUserMessage(ctx, message, "Pinjaman belum bisa dibuat. Cek status hutang atau masa blokir dengan /hutang.")
	}
	account, err = c.wallet.GetAccount(ctx, message.From.ID)
	if err != nil {
		return err
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("Pinjaman %d koin sudah masuk ke saldo. Bayar sebelum %s dengan /bayar <jumlah>.", amount, account.Loan.DueAt.Format("02 Jan 2006 15:04 UTC")))
}

func (c *TelegramController) debt(ctx context.Context, message *service.Message) error {
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	if account.Loan == nil || account.Loan.Remaining <= 0 {
		if time.Now().Before(account.BorrowBlockedUntil) {
			return c.sendUserMessage(ctx, message,
				fmt.Sprintf("Tidak ada hutang aktif. Masa blokir pinjaman berakhir %s.", account.BorrowBlockedUntil.Format("02 Jan 2006 15:04 UTC")))
		}
		return c.sendUserMessage(ctx, message, "Kamu tidak memiliki hutang aktif.")
	}
	status := "Jatuh tempo"
	if time.Now().Before(account.Loan.DueAt) {
		status = "Jatuh tempo pada"
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("Sisa hutang: %d koin. %s %s. Cicil dengan /bayar <jumlah> atau lunasi dengan /bayar all.", account.Loan.Remaining, status, account.Loan.DueAt.Format("02 Jan 2006 15:04 UTC")))
}

func (c *TelegramController) repay(ctx context.Context, message *service.Message, cmd service.Command) error {
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	if account.Loan == nil || account.Loan.Remaining <= 0 {
		return c.sendUserMessage(ctx, message, "Kamu tidak memiliki hutang aktif.")
	}
	amount := cmd.Amount
	if cmd.All {
		amount = account.Loan.Remaining
	}
	if amount > account.Loan.Remaining {
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("Jumlah pembayaran melebihi hutang. Sisa hutangmu %d koin.", account.Loan.Remaining))
	}
	if amount > account.Balance {
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("Saldo tidak cukup. Saldo %d koin, pembayaran yang diminta %d koin.", account.Balance, amount))
	}
	paid, err := c.wallet.Repay(ctx, message.From.ID, amount)
	if err != nil {
		return err
	}
	if !paid {
		return c.sendUserMessage(ctx, message, "Pembayaran tidak dapat diproses karena saldo atau hutang berubah. Cek /hutang dan /balance lalu coba lagi.")
	}
	account, err = c.wallet.GetAccount(ctx, message.From.ID)
	if err != nil {
		return err
	}
	remaining := int64(0)
	if account.Loan != nil {
		remaining = account.Loan.Remaining
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("Pembayaran %d koin berhasil. Sisa hutang %d koin; saldo %d koin.", amount, remaining, account.Balance))
}

func (c *TelegramController) pet(ctx context.Context, message *service.Message, cmd service.Command) error {
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	if cmd.PetBuy {
		if len(account.PetLots) >= service.MaximumChickenLots {
			return c.sendUserMessage(ctx, message, "Kandang sudah penuh. Batasnya 100 hewan.")
		}
		price := animalPrice(cmd.Animal)
		if account.Balance < price {
			return c.sendUserMessage(ctx, message,
				fmt.Sprintf("Saldo tidak cukup. %s berharga %d koin.", animalLabel(cmd.Animal), price))
		}
		bought, err := c.wallet.BuyAnimal(ctx, message.From.ID, cmd.Animal)
		if err != nil {
			return err
		}
		if !bought {
			return c.sendUserMessage(ctx, message, "Pembelian gagal. Saldo mungkin berubah; cek /balance lalu coba lagi.")
		}
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("%s berhasil dibeli seharga %d koin. Hewan menghasilkan 1 %s setiap 12 jam; cek /pet untuk detail.", animalLabel(cmd.Animal), price, animalProduct(cmd.Animal)))
	}

	var chickenCount, cowCount int64
	var nextProduction time.Time
	for _, lot := range account.PetLots {
		switch lot.Type {
		case "chicken":
			chickenCount += lot.Count
		case "cow":
			cowCount += lot.Count
		default:
			continue
		}
		nextAt := lot.ProductionAt.Add(service.PetProductionRate)
		if nextProduction.IsZero() || nextAt.Before(nextProduction) {
			nextProduction = nextAt
		}
	}
	if chickenCount+cowCount == 0 {
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("Kamu belum punya hewan. Beli ayam /pet ayam (%d koin) atau sapi /pet sapi (%d koin).", service.ChickenPrice, service.CowPrice))
	}
	nextText := "siap dipanen sekarang"
	if time.Now().Before(nextProduction) {
		nextText = nextProduction.Format("02 Jan 2006 15:04 UTC")
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("Peternakanmu: %d ayam 🐔, %d sapi 🐄, %d telur 🥚, dan %d susu 🥛. Panen berikutnya: %s. Gunakan /panen untuk mengambil hasil.", chickenCount, cowCount, account.Eggs, account.Milk, nextText))
}

func (c *TelegramController) harvest(ctx context.Context, message *service.Message) error {
	production, err := c.wallet.CollectPetProduction(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	if production.EggsProduced+production.MilkProduced == 0 {
		account, err := c.wallet.GetAccount(ctx, message.From.ID)
		if err != nil {
			return err
		}
		if len(account.PetLots) == 0 {
			return c.sendUserMessage(ctx, message, "Kamu belum punya ayam. Beli dengan /pet ayam terlebih dahulu.")
		}
		return c.sendUserMessage(ctx, message, fmt.Sprintf("Belum ada hasil siap panen. Inventaris: %d telur 🥚 dan %d susu 🥛.", production.EggsTotal, production.MilkTotal))
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("Panen berhasil: +%d telur 🥚 dan +%d susu 🥛. Total: %d telur dan %d susu.", production.EggsProduced, production.MilkProduced, production.EggsTotal, production.MilkTotal))
}

func (c *TelegramController) sellResource(ctx context.Context, message *service.Message, cmd service.Command) error {
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	amount := cmd.Amount
	if cmd.All {
		if cmd.Product == "telur" {
			amount = account.Eggs
		} else {
			amount = account.Milk
		}
	}
	if amount <= 0 {
		return c.sendUserMessage(ctx, message, "Kamu belum punya resource itu untuk dijual. Gunakan /panen terlebih dahulu.")
	}
	sold, err := c.wallet.SellResource(ctx, message.From.ID, cmd.Product, amount)
	if err != nil {
		return err
	}
	if !sold {
		available := account.Eggs
		if cmd.Product == "susu" {
			available = account.Milk
		}
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("Stok %s tidak cukup. Inventaris saat ini %d.", cmd.Product, available))
	}
	account, err = c.wallet.GetAccount(ctx, message.From.ID)
	if err != nil {
		return err
	}
	price := service.EggSellPrice
	if cmd.Product == "susu" {
		price = service.MilkSellPrice
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("Berhasil menjual %d %s seharga %d koin. Saldo sekarang %d koin.", amount, cmd.Product, amount*price, account.Balance))
}

func (c *TelegramController) sellAnimal(ctx context.Context, message *service.Message, cmd service.Command) error {
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	sold, revenue, err := c.wallet.SellAnimals(ctx, message.From.ID, cmd.Animal, cmd.Amount, cmd.Meat)
	if err != nil {
		return err
	}
	if !sold {
		return c.sendUserMessage(ctx, message, fmt.Sprintf("Jumlah %s tidak mencukupi untuk dijual.", animalLabel(cmd.Animal)))
	}
	account, err = c.wallet.GetAccount(ctx, message.From.ID)
	if err != nil {
		return err
	}
	messageText := fmt.Sprintf("Berhasil menjual %d %s hidup seharga %d koin; harga jual memang di bawah harga beli.", cmd.Amount, animalLabel(cmd.Animal), revenue)
	if cmd.Meat {
		messageText = fmt.Sprintf("Daging dari %d %s terjual seharga %d koin. Hewan yang dipotong sudah dihapus dari peternakan.", cmd.Amount, animalLabel(cmd.Animal), revenue)
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("%s Saldo sekarang %d koin.", messageText, account.Balance))
}

func animalPrice(animal string) int64 {
	if animal == "cow" {
		return service.CowPrice
	}
	return service.ChickenPrice
}

func animalLabel(animal string) string {
	if animal == "cow" {
		return "Sapi 🐄"
	}
	return "Ayam 🐔"
}

func animalProduct(animal string) string {
	if animal == "cow" {
		return "susu 🥛"
	}
	return "telur 🥚"
}

func (c *TelegramController) runLoanReminders(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		c.sendOverdueLoanWarnings(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *TelegramController) sendOverdueLoanWarnings(ctx context.Context) {
	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	reminders, err := c.wallet.FindOverdueLoans(queryCtx, time.Now().UTC())
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("find overdue loan warnings: %v", err)
		}
		return
	}
	for _, reminder := range reminders {
		warning := fmt.Sprintf("⚠️ Pinjamanmu jatuh tempo. Sisa hutang %d koin. Tidak ada denda, tetapi kamu tidak dapat meminjam lagi selama 48 jam setelah peringatan ini. Gunakan /bayar <jumlah> untuk mencicil.", reminder.Remaining)
		err := c.telegram.SendMentionMessage(ctx, reminder.TelegramID, 0, reminder.TelegramID, reminder.FirstName, warning)
		if err != nil && reminder.ChatID != 0 {
			err = c.telegram.SendMentionMessage(ctx, reminder.ChatID, reminder.ThreadID, reminder.TelegramID, reminder.FirstName,
				warning+" Jika bot belum bisa mengirim pesan pribadi, silakan hubungi saya di chat ini.")
		}
		if err != nil {
			log.Printf("send overdue loan warning to user %d: %v", reminder.TelegramID, err)
			continue
		}
		markCtx, cancelMark := context.WithTimeout(ctx, 10*time.Second)
		_, err = c.wallet.MarkLoanWarningSent(markCtx, reminder, time.Now().UTC())
		cancelMark()
		if err != nil && ctx.Err() == nil {
			log.Printf("mark overdue loan warning for user %d: %v", reminder.TelegramID, err)
		}
	}
}

func (c *TelegramController) register(ctx context.Context, message *service.Message) error {
	created, err := c.wallet.Register(ctx, message.From.ID, message.From.Username, message.From.FirstName)
	if err != nil {
		return err
	}
	if !created {
		return c.sendUserMessage(ctx, message, "Kamu sudah terdaftar. Gunakan /balance untuk melihat saldo.")
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("Pendaftaran berhasil, %s! Saldo awalmu %d koin. Gunakan /dice untuk bermain.", message.From.FirstName, service.StartingBalance))
}

func (c *TelegramController) balance(ctx context.Context, message *service.Message) error {
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("Saldo %s: %d koin\nMenang: %d | Kalah: %d", message.From.FirstName, account.Balance, account.Wins, account.Losses))
}

func (c *TelegramController) daily(ctx context.Context, message *service.Message) error {
	claimed, err := c.wallet.ClaimDaily(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	if !claimed {
		return c.sendUserMessage(ctx, message, "Bonus harian sudah diklaim. Coba lagi setelah 24 jam.")
	}
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err != nil {
		return err
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("Bonus harian: +%d koin. Saldo sekarang %d koin.", service.DailyReward, account.Balance))
}

func (c *TelegramController) roll(ctx context.Context, message *service.Message, cmd service.Command) error {
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	if cmd.AllIn {
		cmd.Bet = account.Balance
	}
	if cmd.Bet <= 0 {
		return c.sendUserMessage(ctx, message, "Saldo kamu kosong. Klaim /daily untuk mendapatkan koin.")
	}
	if account.Balance < cmd.Bet {
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("Saldo tidak cukup untuk taruhan %d koin. Saldo kamu %d koin; klaim /daily untuk bonus.", cmd.Bet, account.Balance))
	}

	dice, err := c.telegram.SendDice(ctx, message.Chat.ID, message.MessageThreadID, cmd.Emoji)
	if err != nil {
		return err
	}
	won := service.IsWinningRoll(dice.Emoji, dice.Value)
	settled, err := c.wallet.SettleRoll(ctx, message.From.ID, cmd.Bet, won)
	if err != nil {
		return err
	}
	if !settled {
		return c.sendUserMessage(ctx, message,
			"Saldo tidak cukup saat taruhan diproses. Tidak ada koin yang dipotong; coba lagi.")
	}
	account, err = c.wallet.GetAccount(ctx, message.From.ID)
	if err != nil {
		return err
	}
	if won {
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("🎉 Kamu mendapatkan hadiah sebesar %d koin! Taruhan %d dikembalikan. Saldo sekarang %d koin.", cmd.Bet*2, cmd.Bet, account.Balance))
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("😿 Kamu kurang beruntung. Taruhan %d koin hilang. Saldo sekarang %d koin.", cmd.Bet, account.Balance))
}

func (c *TelegramController) sendNotRegistered(ctx context.Context, message *service.Message) error {
	return c.sendUserMessage(ctx, message, "Kamu belum terdaftar. Daftarkan akunmu dulu dengan /register.")
}

func (c *TelegramController) sendUserMessage(ctx context.Context, message *service.Message, text string) error {
	return c.telegram.SendMentionMessage(ctx, message.Chat.ID, message.MessageThreadID,
		message.From.ID, message.From.FirstName, text)
}

const helpText = "🎲 Bot Dadu Grup\n/register — daftar dan dapat 1.000 koin awal\n/balance — lihat saldo dan statistik\n/daily — klaim 500 koin setiap 24 jam\n/dice [taruhan] [emoji] — main (taruhan default 100)\n/all [emoji] — pertaruhkan seluruh saldo\nNilai menang: 🎲🎯🎳 5-6; 🏀⚽ 4-5; 🎰 jackpot 64. Hadiah total 2x taruhan.\n/pinjam <jumlah> — pinjam maksimal 500 koin, jatuh tempo 24 jam\n/hutang — cek sisa hutang dan tenggat\n/bayar <jumlah|all> — cicil atau lunasi hutang\n/pet — lihat ternak; /pet ayam (300 koin), /pet sapi (800 koin) untuk membeli\n/panen — ambil telur dan susu tiap 12 jam\n/jual telur|susu <jumlah|all> — jual resource\n/jual ternak ayam|sapi [jumlah] — jual hidup di bawah harga beli\n/jual daging ayam|sapi [jumlah] — potong dan jual daging; ternak dihapus. Peringatan pinjaman dikirim saat jatuh tempo; blokir pinjaman baru 48 jam tanpa denda."

func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
