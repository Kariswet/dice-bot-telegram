package controller

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"time"

	"dice-bot-telegram/model"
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
	case "gift":
		return c.gift(ctx, message)
	case "raid":
		return c.raid(ctx, message, cmd.Tier)
	case "borrow":
		return c.borrow(ctx, message, cmd.Amount)
	case "debt":
		return c.debt(ctx, message)
	case "pay":
		return c.repay(ctx, message, cmd)
	case "pet":
		return c.pet(ctx, message, cmd)
	case "farm":
		return c.farm(ctx, message, cmd)
	case "item":
		return c.item(ctx, message, cmd)
	case "send":
		return c.send(ctx, message, cmd)
	case "harvest":
		return c.harvest(ctx, message)
	case "sell":
		if cmd.Animal != "" {
			return c.sellAnimal(ctx, message, cmd)
		}
		return c.sellResource(ctx, message, cmd)
	case "play", "all":
		return c.roll(ctx, message, cmd)
	default:
		return nil
	}
}

func (c *TelegramController) borrow(ctx context.Context, message *service.Message, amount int64) error {
	if amount > service.MaximumLoan {
		return c.sendUserMessage(ctx, message, fmt.Sprintf("Jumlah pinjaman melebihi batas.\nMaksimal: %d koin", service.MaximumLoan))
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
			fmt.Sprintf("Masih ada hutang aktif.\n\nSisa: %d koin\nCek /debt atau bayar dengan /pay.", account.Loan.Remaining))
	}
	if time.Now().Before(account.BorrowBlockedUntil) {
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("Pinjaman belum tersedia.\n\nCoba lagi setelah: %s", account.BorrowBlockedUntil.Format("02 Jan 2006 15:04 UTC")))
	}
	created, err := c.wallet.Borrow(ctx, message.From.ID, amount, message.Chat.ID, message.MessageThreadID)
	if err != nil {
		return err
	}
	if !created {
		return c.sendUserMessage(ctx, message, "Pinjaman belum bisa dibuat. Cek status hutang atau masa blokir dengan /debt.")
	}
	account, err = c.wallet.GetAccount(ctx, message.From.ID)
	if err != nil {
		return err
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("💳 Pinjaman berhasil\n\nJumlah: %d koin\nJatuh tempo: %s\nBayar dengan /pay <amount>.", amount, account.Loan.DueAt.Format("02 Jan 2006 15:04 UTC")))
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
				fmt.Sprintf("Tidak ada hutang aktif.\n\nPinjaman dapat diajukan kembali setelah: %s", account.BorrowBlockedUntil.Format("02 Jan 2006 15:04 UTC")))
		}
		return c.sendUserMessage(ctx, message, "Kamu tidak memiliki hutang aktif.")
	}
	status := "Jatuh tempo"
	if time.Now().Before(account.Loan.DueAt) {
		status = "Jatuh tempo pada"
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("💳 Status hutang\n\nSisa: %d koin\n%s: %s\nCicil: /pay <amount>\nLunasi: /pay all", account.Loan.Remaining, status, account.Loan.DueAt.Format("02 Jan 2006 15:04 UTC")))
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
			fmt.Sprintf("Pembayaran melebihi sisa hutang.\nSisa: %d koin", account.Loan.Remaining))
	}
	if amount > account.Balance {
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("Saldo tidak cukup.\n\nSaldo: %d koin\nPembayaran: %d koin", account.Balance, amount))
	}
	paid, err := c.wallet.Repay(ctx, message.From.ID, amount)
	if err != nil {
		return err
	}
	if !paid {
		return c.sendUserMessage(ctx, message, "Pembayaran tidak dapat diproses karena saldo atau hutang berubah. Cek /debt dan /balance lalu coba lagi.")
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
		fmt.Sprintf("✅ Pembayaran berhasil\n\nDibayar: %d koin\nSisa hutang: %d koin\nSaldo: %d koin", amount, remaining, account.Balance))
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
		var animalCount int64
		for _, lot := range account.PetLots {
			animalCount += lot.Count
		}
		if animalCount+cmd.Amount > service.MaximumAnimals {
			return c.sendUserMessage(ctx, message, "Kandang sudah penuh. Batasnya 1000 hewan.")
		}
		price := animalPrice(cmd.Animal) * cmd.Amount
		if account.Balance < price {
			return c.sendUserMessage(ctx, message,
				fmt.Sprintf("Saldo tidak cukup. %d %s berharga %d koin.", cmd.Amount, animalLabel(cmd.Animal), price))
		}
		bought, err := c.wallet.BuyAnimal(ctx, message.From.ID, cmd.Animal, cmd.Amount)
		if err != nil {
			return err
		}
		if !bought {
			return c.sendUserMessage(ctx, message, "Pembelian gagal. Saldo mungkin berubah; cek /balance lalu coba lagi.")
		}
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("✅ Pembelian berhasil\n\n%d %s\nTotal: %d koin\nProduksi: 1 %s per hewan setiap 12 jam", cmd.Amount, animalLabel(cmd.Animal), price, animalProduct(cmd.Animal)))
	}

	var chickenCount, cowCount, sheepCount, duckCount, goatCount int64
	var nextProduction time.Time
	for _, lot := range account.PetLots {
		switch lot.Type {
		case "chicken":
			chickenCount += lot.Count
		case "cow":
			cowCount += lot.Count
		case "sheep":
			sheepCount += lot.Count
		case "duck":
			duckCount += lot.Count
		case "goat":
			goatCount += lot.Count
		default:
			continue
		}
		nextAt := lot.ProductionAt.Add(service.PetProductionRate)
		if nextProduction.IsZero() || nextAt.Before(nextProduction) {
			nextProduction = nextAt
		}
	}
	if chickenCount+cowCount+sheepCount+duckCount+goatCount == 0 {
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("🐾 Peternakanmu masih kosong\n\n/pet chicken — %d koin\n/pet cow — %d koin\n/pet sheep — %d koin\n/pet duck — %d koin\n/pet goat — %d koin", service.ChickenPrice, service.CowPrice, service.SheepPrice, service.DuckPrice, service.GoatPrice))
	}
	nextText := "siap dipanen sekarang"
	if time.Now().Before(nextProduction) {
		nextText = nextProduction.Format("02 Jan 2006 15:04 UTC")
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("🐾 Ternakmu\n\n🐔 Ayam: %d\n🐄 Sapi: %d\n🐑 Domba: %d\n🦆 Bebek: %d\n🐐 Kambing: %d\n\nPanen berikutnya: %s\nGunakan /harvest untuk mengambil hasil.", chickenCount, cowCount, sheepCount, duckCount, goatCount, nextText))
}

func (c *TelegramController) farm(ctx context.Context, message *service.Message, cmd service.Command) error {
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	if cmd.FarmPlant {
		price := cropPrice(cmd.Crop)
		cost := price * cmd.Amount
		if account.Balance < cost {
			return c.sendUserMessage(ctx, message, fmt.Sprintf("Saldo tidak cukup. Menanam %d %s membutuhkan %d koin.", cmd.Amount, cropLabel(cmd.Crop), cost))
		}
		planted, err := c.wallet.PlantCrop(ctx, message.From.ID, cmd.Crop, cmd.Amount)
		if err != nil {
			return err
		}
		if !planted {
			return c.sendUserMessage(ctx, message, "Penanaman gagal. Periksa saldo atau batas 1.000 tanaman.")
		}
		return c.sendUserMessage(ctx, message, fmt.Sprintf("🌱 Berhasil menanam %d %s\nBiaya bibit: %d koin\nHasil: %d per tanaman\nSiap panen dalam %s.", cmd.Amount, cropLabel(cmd.Crop), cost, cropHarvestAmount(cmd.Crop), cropGrowthLabel(cmd.Crop)))
	}

	if len(account.CropLots) == 0 {
		return c.sendUserMessage(ctx, message, fmt.Sprintf("🌾 Ladangmu kosong\n\n/farm plant wheat [jumlah] — bibit %d koin, hasil 3 setelah 12 jam\n/farm plant corn [jumlah] — bibit %d koin, hasil 2 setelah 18 jam\n/farm plant carrot [jumlah] — bibit %d koin, hasil 2 setelah 8 jam", service.WheatSeedPrice, service.CornSeedPrice, service.CarrotSeedPrice))
	}
	lines := []string{"🌾 Ladangmu", ""}
	for _, crop := range []string{"wheat", "corn", "carrot"} {
		var count int64
		var readyAt time.Time
		for _, lot := range account.CropLots {
			if lot.Type == crop {
				count += lot.Count
				if readyAt.IsZero() || lot.ReadyAt.Before(readyAt) {
					readyAt = lot.ReadyAt
				}
			}
		}
		if count == 0 {
			continue
		}
		status := "siap dipanen"
		if time.Now().Before(readyAt) {
			status = "panen " + readyAt.Format("02 Jan 2006 15:04 MST")
		}
		lines = append(lines, fmt.Sprintf("%s: %d tanaman — %s", cropLabel(crop), count, status))
	}
	lines = append(lines, "", "Gunakan /harvest untuk mengambil hasil yang matang.")
	return c.sendUserMessage(ctx, message, joinLines(lines))
}

func cropPrice(crop string) int64 {
	switch crop {
	case "wheat":
		return service.WheatSeedPrice
	case "corn":
		return service.CornSeedPrice
	default:
		return service.CarrotSeedPrice
	}
}

func cropLabel(crop string) string {
	switch crop {
	case "wheat":
		return "gandum 🌾"
	case "corn":
		return "jagung 🌽"
	default:
		return "wortel 🥕"
	}
}

func cropGrowthLabel(crop string) string {
	switch crop {
	case "wheat":
		return "12 jam"
	case "corn":
		return "18 jam"
	default:
		return "8 jam"
	}
}

func cropHarvestAmount(crop string) int64 {
	if crop == "wheat" {
		return 3
	}
	return 2
}

func (c *TelegramController) item(ctx context.Context, message *service.Message, cmd service.Command) error {
	if cmd.ItemUse {
		used, animalCount, err := c.wallet.UseProductionItem(ctx, message.From.ID, cmd.Item, cmd.Amount)
		if err == service.ErrNotRegistered {
			return c.sendNotRegistered(ctx, message)
		}
		if err != nil {
			return err
		}
		if !used {
			return c.sendUserMessage(ctx, message, "Item tidak cukup atau kamu belum memiliki ternak yang bisa dipercepat. Cek /item dan /pet.")
		}
		advance := int64(6)
		label := "radio"
		if cmd.Item == "fertilizer" {
			advance = 3
			label = "pupuk"
		}
		return c.sendUserMessage(ctx, message, fmt.Sprintf("⚡ %d %s digunakan\n\nWaktu produksi ternak dan tanaman dipercepat %d jam.\nLot terdampak: %d\nCek hasil dengan /harvest.", cmd.Amount, label, advance*cmd.Amount, animalCount))
	}

	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("🎒 Inventaris\n\n🥚 Telur: %d\n🥛 Susu: %d\n🧶 Wol: %d\n🌾 Gandum: %d\n🌽 Jagung: %d\n🥕 Wortel: %d\n📻 Radio: %d\n🌱 Pupuk: %d\n\n/item use radio [jumlah] — percepat produksi 6 jam per radio\n/item use fertilizer [jumlah] — percepat produksi 3 jam per pupuk\n/sell <egg|milk|wool|wheat|corn|carrot> <jumlah|all> — jual hasil", account.Eggs, account.Milk, account.Wool, account.Crops["wheat"], account.Crops["corn"], account.Crops["carrot"], account.Items["radio"], account.Items["fertilizer"]))
}

func (c *TelegramController) send(ctx context.Context, message *service.Message, cmd service.Command) error {
	recipient, err := c.wallet.GetAccountByUsername(ctx, cmd.Recipient)
	if err == service.ErrNotRegistered {
		return c.sendUserMessage(ctx, message, fmt.Sprintf("User @%s belum terdaftar.", cmd.Recipient))
	}
	if err != nil {
		return err
	}
	if recipient.TelegramID == message.From.ID {
		return c.sendUserMessage(ctx, message, "Kamu tidak bisa mengirim hadiah ke akun sendiri.")
	}
	sender, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}

	var sent bool
	var description string
	switch cmd.TransferType {
	case "gold":
		if sender.Balance < cmd.Amount {
			return c.sendUserMessage(ctx, message, fmt.Sprintf("Saldo tidak cukup untuk dikirim. Saldo kamu: %d koin.", sender.Balance))
		}
		sent, err = c.wallet.TransferGold(ctx, message.From.ID, recipient.TelegramID, cmd.Amount)
		description = fmt.Sprintf("%d koin", cmd.Amount)
	case "item":
		available := itemCount(sender, cmd.Item)
		if available < cmd.Amount {
			return c.sendUserMessage(ctx, message, fmt.Sprintf("Item %s tidak cukup. Stok kamu: %d.", cmd.Item, available))
		}
		sent, err = c.wallet.TransferItem(ctx, message.From.ID, recipient.TelegramID, cmd.Item, cmd.Amount)
		description = fmt.Sprintf("%d %s", cmd.Amount, cmd.Item)
	case "pet":
		available := animalCount(sender, cmd.Animal)
		if available < cmd.Amount {
			return c.sendUserMessage(ctx, message, fmt.Sprintf("Jumlah %s tidak cukup untuk dikirim. Kamu punya %d.", cmd.Animal, available))
		}
		if animalCount(recipient, "")+cmd.Amount > service.MaximumAnimals {
			return c.sendUserMessage(ctx, message, "Kandang penerima tidak cukup. Batasnya 1000 hewan.")
		}
		sent, err = c.wallet.TransferAnimal(ctx, message.From.ID, recipient.TelegramID, cmd.Animal, cmd.Amount)
		description = fmt.Sprintf("%d %s", cmd.Amount, cmd.Animal)
	default:
		return c.sendUserMessage(ctx, message, "Jenis hadiah tidak dikenal.")
	}
	if err != nil {
		return err
	}
	if !sent {
		return c.sendUserMessage(ctx, message, "Pengiriman gagal karena data berubah. Cek saldo atau item lalu coba lagi.")
	}
	return c.sendUserMessage(ctx, message, fmt.Sprintf("🎁 Berhasil mengirim %s kepada @%s.", description, cmd.Recipient))
}

func itemCount(account model.UserAccount, item string) int64 {
	switch item {
	case "egg":
		return account.Eggs
	case "milk":
		return account.Milk
	case "wool":
		return account.Wool
	case "wheat", "corn", "carrot":
		return account.Crops[item]
	default:
		return account.Items[item]
	}
}

func animalCount(account model.UserAccount, animal string) int64 {
	var count int64
	for _, lot := range account.PetLots {
		if animal == "" || lot.Type == animal {
			count += lot.Count
		}
	}
	return count
}

func (c *TelegramController) harvest(ctx context.Context, message *service.Message) error {
	production, err := c.wallet.CollectPetProduction(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	produced := production.EggsProduced + production.MilkProduced + production.WoolProduced
	for _, amount := range production.CropsProduced {
		produced += amount
	}
	if produced == 0 {
		account, err := c.wallet.GetAccount(ctx, message.From.ID)
		if err != nil {
			return err
		}
		if len(account.PetLots) == 0 && len(account.CropLots) == 0 {
			return c.sendUserMessage(ctx, message, "Belum ada ternak atau tanaman. Mulai dengan /pet atau /farm.")
		}
		return c.sendUserMessage(ctx, message, "Belum ada hasil siap panen. Cek ladang dengan /farm dan stok dengan /item.")
	}
	lines := []string{"🌾 Panen berhasil", "", fmt.Sprintf("🥚 Telur: +%d (total %d)", production.EggsProduced, production.EggsTotal), fmt.Sprintf("🥛 Susu: +%d (total %d)", production.MilkProduced, production.MilkTotal), fmt.Sprintf("🧶 Wol: +%d (total %d)", production.WoolProduced, production.WoolTotal)}
	for _, crop := range []string{"wheat", "corn", "carrot"} {
		if amount := production.CropsProduced[crop]; amount > 0 {
			lines = append(lines, fmt.Sprintf("%s: +%d (total %d)", cropLabel(crop), amount, production.CropsTotal[crop]))
		}
	}
	return c.sendUserMessage(ctx, message, joinLines(lines))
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
		amount = itemCount(account, cmd.Product)
	}
	if amount <= 0 {
		return c.sendUserMessage(ctx, message, "Stok hasil ternak kosong. Gunakan /harvest terlebih dahulu.")
	}
	sold, err := c.wallet.SellResource(ctx, message.From.ID, cmd.Product, amount)
	if err != nil {
		return err
	}
	if !sold {
		available := itemCount(account, cmd.Product)
		return c.sendUserMessage(ctx, message,
			fmt.Sprintf("Stok %s tidak cukup. Inventaris saat ini %d.", cmd.Product, available))
	}
	account, err = c.wallet.GetAccount(ctx, message.From.ID)
	if err != nil {
		return err
	}
	price := resourcePrice(cmd.Product)
	label := resourceLabel(cmd.Product)
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("💰 Penjualan berhasil\n\n%d %s\nPendapatan: %d koin\nSaldo: %d koin", amount, label, amount*price, account.Balance))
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
	messageText := fmt.Sprintf("💰 Penjualan ternak berhasil\n\n%d %s (hidup)\nPendapatan: %d koin\nHarga jual di bawah harga beli.", cmd.Amount, animalLabel(cmd.Animal), revenue)
	if cmd.Meat {
		messageText = fmt.Sprintf("🥩 Penjualan daging berhasil\n\n%d %s dipotong\nPendapatan: %d koin\nHewan sudah dihapus dari peternakan.", cmd.Amount, animalLabel(cmd.Animal), revenue)
	}
	return c.sendUserMessage(ctx, message,
		fmt.Sprintf("%s\nSaldo: %d koin", messageText, account.Balance))
}

func animalPrice(animal string) int64 {
	switch animal {
	case "cow":
		return service.CowPrice
	case "sheep":
		return service.SheepPrice
	case "duck":
		return service.DuckPrice
	case "goat":
		return service.GoatPrice
	default:
		return service.ChickenPrice
	}
}

func animalLabel(animal string) string {
	switch animal {
	case "cow":
		return "Sapi 🐄"
	case "sheep":
		return "Domba 🐑"
	case "duck":
		return "Bebek 🦆"
	case "goat":
		return "Kambing 🐐"
	default:
		return "Ayam 🐔"
	}
}

func animalProduct(animal string) string {
	switch animal {
	case "cow", "goat":
		return "susu 🥛"
	case "sheep":
		return "wol 🧶"
	default:
		return "telur 🥚"
	}
}

func resourcePrice(product string) int64 {
	switch product {
	case "egg":
		return service.EggSellPrice
	case "milk":
		return service.MilkSellPrice
	case "wool":
		return service.WoolSellPrice
	case "wheat":
		return service.WheatSellPrice
	case "corn":
		return service.CornSellPrice
	default:
		return service.CarrotSellPrice
	}
}

func resourceLabel(product string) string {
	switch product {
	case "egg":
		return "telur 🥚"
	case "milk":
		return "susu 🥛"
	case "wool":
		return "wol 🧶"
	case "wheat":
		return "gandum 🌾"
	case "corn":
		return "jagung 🌽"
	default:
		return "wortel 🥕"
	}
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
		warning := fmt.Sprintf("⚠️ Pinjamanmu jatuh tempo.\n\nSisa hutang: %d koin\nTidak ada denda. Pinjaman baru diblokir selama 48 jam setelah peringatan ini.\nBayar dengan /pay <amount>.", reminder.Remaining)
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
		fmt.Sprintf("✅ Pendaftaran berhasil, %s!\n\nSaldo awal: %d koin\nMulai bermain dengan /play dart 100.", message.From.FirstName, service.StartingBalance))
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
		fmt.Sprintf("👛 Saldo %s\n\nKoin: %d\nMenang: %d\nKalah: %d", message.From.FirstName, account.Balance, account.Wins, account.Losses))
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
		fmt.Sprintf("🎁 Bonus harian diklaim\n\n+%d koin\nSaldo: %d koin", service.DailyReward, account.Balance))
}

func (c *TelegramController) gift(ctx context.Context, message *service.Message) error {
	claimed, balance, err := c.wallet.ClaimGift(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendNotRegistered(ctx, message)
	}
	if err != nil {
		return err
	}
	if !claimed {
		return c.sendUserMessage(ctx, message, "🎁 Hadiah kejutanmu sudah pernah diklaim. Hadiah ini hanya tersedia sekali per akun.")
	}
	return c.sendUserMessage(ctx, message, fmt.Sprintf("🎉 Hadiah kejutan untukmu!\n\n+10.000 koin\nSaldo sekarang: %d koin", balance))
}

func (c *TelegramController) raid(ctx context.Context, message *service.Message, tier string) error {
	fees := map[string]int64{"easy": 100, "normal": 300, "hard": 500}
	fee, ok := fees[tier]
	if !ok {
		return c.sendDelayedUserMessage(ctx, message, "Tingkatan raid tidak dikenal. Pilih easy, normal, atau hard.")
	}
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return c.sendDelayedUserMessage(ctx, message, "Kamu belum terdaftar. Daftarkan akunmu dulu dengan /register.")
	}
	if err != nil {
		return err
	}
	raidsToday := account.RaidsToday
	if account.RaidDay != service.RaidDayKey(time.Now()) {
		raidsToday = 0
	}
	if raidsToday >= service.MaximumDailyRaids {
		return c.sendDelayedUserMessage(ctx, message, fmt.Sprintf("Batas raid harian tercapai (%d/%d). Coba lagi setelah tengah malam waktu Jakarta.", raidsToday, service.MaximumDailyRaids))
	}
	if account.Balance < fee {
		return c.sendDelayedUserMessage(ctx, message, fmt.Sprintf("Saldo tidak cukup untuk raid %s. Biaya masuk %d koin; saldomu %d.", tier, fee, account.Balance))
	}

	outcome := rollRaidOutcome(tier)
	result, settled, err := c.wallet.SettleRaid(ctx, message.From.ID, fee, outcome)
	if err != nil {
		return err
	}
	if !settled {
		account, accountErr := c.wallet.GetAccount(ctx, message.From.ID)
		if accountErr == nil && account.RaidDay == service.RaidDayKey(time.Now()) && account.RaidsToday >= service.MaximumDailyRaids {
			return c.sendDelayedUserMessage(ctx, message, fmt.Sprintf("Batas raid harian tercapai (%d/%d). Coba lagi setelah tengah malam waktu Jakarta.", service.MaximumDailyRaids, service.MaximumDailyRaids))
		}
		return c.sendDelayedUserMessage(ctx, message, "Saldo berubah saat raid diproses. Tidak ada biaya yang dipotong; coba lagi.")
	}

	lines := []string{fmt.Sprintf("⚔️ Raid %s selesai", tier), "", fmt.Sprintf("Biaya masuk: -%d koin", result.EntryFee)}
	if result.Loss > 0 {
		lines = append(lines, fmt.Sprintf("💥 Kamu kurang beruntung dan kehilangan %d koin.", result.Loss))
	}
	if result.Coins > 0 {
		lines = append(lines, fmt.Sprintf("💰 Harta ditemukan: +%d koin", result.Coins))
	}
	for _, item := range []string{"egg", "milk", "wool", "radio", "fertilizer"} {
		if amount := result.Products[item]; amount > 0 {
			lines = append(lines, fmt.Sprintf("🎒 Item ditemukan: %d %s", amount, item))
		}
	}
	if result.Animal != "" {
		lines = append(lines, fmt.Sprintf("🐾 Hewan ditemukan: 1 %s (sudah masuk peternakan)", result.Animal))
	}
	if result.Loss == 0 && result.Coins == 0 && len(result.Products) == 0 && result.Animal == "" {
		lines = append(lines, "Kamu pulang tanpa harta.")
	}
	lines = append(lines, "", fmt.Sprintf("Saldo sekarang: %d koin", result.Balance))
	return c.sendDelayedUserMessage(ctx, message, joinLines(lines))
}

func rollRaidOutcome(tier string) service.RaidOutcome {
	fee := map[string]int64{"easy": 100, "normal": 300, "hard": 500}[tier]
	roll := rand.Intn(100)
	outcome := service.RaidOutcome{}
	switch {
	case roll < 15:
		outcome.Loss = fee * int64(1+rand.Intn(2)) / 2
	case roll < 18:
		outcome.Products = map[string]int64{randomFarmProduct(): 1}
	case roll < 38:
		outcome.Products = map[string]int64{randomFarmProduct(): int64(2 + rand.Intn(2))}
	case roll < 58:
		first, second := randomFarmPair()
		outcome.Products = map[string]int64{first: 1, second: 1}
	case roll < 73:
		goldBounds := map[string][2]int64{
			"easy": {125, 225}, "normal": {175, 275}, "hard": {225, 350},
		}[tier]
		outcome.Coins = randomBetween(goldBounds[0], goldBounds[1])
		outcome.Products = map[string]int64{randomFarmProduct(): 1}
	case roll < 85:
		bounds := map[string][2]int64{
			"easy": {75, 175}, "normal": {125, 300}, "hard": {350, 700},
		}[tier]
		outcome.Coins = randomBetween(bounds[0], bounds[1])
	case roll < 92:
		outcome.Animal = []string{"chicken", "cow", "sheep", "duck", "goat"}[rand.Intn(5)]
	default:
		outcome.Products = map[string]int64{[]string{"radio", "fertilizer"}[rand.Intn(2)]: 1}
	}
	return outcome
}

func randomFarmProduct() string {
	return []string{"egg", "milk", "wool"}[rand.Intn(3)]
}

func randomFarmPair() (string, string) {
	products := []string{"egg", "milk", "wool"}
	first := rand.Intn(len(products))
	second := (first + 1 + rand.Intn(len(products)-1)) % len(products)
	return products[first], products[second]
}

func randomBetween(min, max int64) int64 {
	return min + int64(rand.Int63n(max-min+1))
}

func joinLines(lines []string) string {
	result := ""
	for i, line := range lines {
		if i > 0 {
			result += "\n"
		}
		result += line
	}
	return result
}

func (c *TelegramController) roll(ctx context.Context, message *service.Message, cmd service.Command) error {
	sendResult := c.sendUserMessage
	if cmd.Name == "play" {
		sendResult = c.sendDelayedUserMessage
	}
	account, err := c.wallet.GetAccount(ctx, message.From.ID)
	if err == service.ErrNotRegistered {
		return sendResult(ctx, message, "Kamu belum terdaftar. Daftarkan akunmu dulu dengan /register.")
	}
	if err != nil {
		return err
	}
	if cmd.AllIn {
		cmd.Bet = account.Balance
	}
	if cmd.Bet <= 0 {
		return sendResult(ctx, message, "Saldo kamu kosong. Klaim /daily untuk mendapatkan koin.")
	}
	if account.Balance < cmd.Bet {
		return sendResult(ctx, message,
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
		return sendResult(ctx, message,
			"Saldo tidak cukup saat taruhan diproses. Tidak ada koin yang dipotong; coba lagi.")
	}
	account, err = c.wallet.GetAccount(ctx, message.From.ID)
	if err != nil {
		return err
	}
	if won {
		return sendResult(ctx, message,
			fmt.Sprintf("🎉 Kamu menang!\n\nHadiah: %d koin\nTaruhan kembali: %d koin\nSaldo: %d koin", cmd.Bet*2, cmd.Bet, account.Balance))
	}
	return sendResult(ctx, message,
		fmt.Sprintf("😿 Kamu kurang beruntung.\n\nTaruhan hilang: %d koin\nSaldo: %d koin", cmd.Bet, account.Balance))
}

func (c *TelegramController) sendNotRegistered(ctx context.Context, message *service.Message) error {
	return c.sendUserMessage(ctx, message, "Kamu belum terdaftar. Daftarkan akunmu dulu dengan /register.")
}

func (c *TelegramController) sendUserMessage(ctx context.Context, message *service.Message, text string) error {
	return c.telegram.SendMentionMessage(ctx, message.Chat.ID, message.MessageThreadID,
		message.From.ID, message.From.FirstName, text)
}

func (c *TelegramController) sendDelayedUserMessage(ctx context.Context, message *service.Message, text string) error {
	// Give Telegram's dice animation time to finish before /play or /raid results appear.
	if !wait(ctx, 2*time.Second) {
		return ctx.Err()
	}
	return c.sendUserMessage(ctx, message, text)
}

const helpText = `🎲 Bot Dadu Grup

ACCOUNT
/register — buat akun, saldo awal 5.000 koin
/balance — saldo dan statistik
/daily — klaim 2500 koin setiap 24 jam
/gift — klaim hadiah kejutan 10.000 koin, satu kali per akun

GAMES
/play [game] [bet] — contoh: /play dart 100
/all [game] — pertaruhkan seluruh saldo
Game yang bisa dipakai setelah /play atau /all:
dice → animasi dadu 🎲
dart → dart 🎯
penalty atau football → sepak bola ⚽
basket atau basketball → basket 🏀
bowling → bowling 🎳
slot → mesin slot 🎰

Taruhan default: 100 koin. Contoh: /play penalty 250, /play 250 (dice), /play all dart. Hadiah menang total 2x taruhan.

RAID
/raid [easy|normal|hard] — masuk dungeon, default easy
Biaya masuk: easy 100, normal 300, hard 500 koin. Maksimal 3 raid per hari untuk semua tingkat.
Hadiah koin: easy 75–175, normal 125–300, hard 350–700. Peluang mendapat tepat 1 egg/milk/wool hanya 3%; biasanya hasil ternak datang 2–3 sejenis atau dua jenis masing-masing 1. Kadang item disertai 125–350 koin (jumlah menyesuaikan tingkat raid). Raid juga bisa memberi hewan, radio, pupuk, atau kerugian.

LOANS
/borrow <amount> — pinjam maksimal 1.000.000 koin, jatuh tempo 24 jam
/debt — cek hutang dan tenggat
/pay <amount|all> — cicil atau lunasi

FARM
/pet — lihat daftar ternak
/pet <chicken|cow|sheep|duck|goat> [amount] — beli ternak (maksimal 1000)
/farm — lihat ladang
/farm plant <wheat|corn|carrot> [amount] — beli bibit dan tanam (maksimal 100 per command)
/harvest — ambil hasil ternak dan tanaman yang sudah matang
/item — lihat hasil ternak, hasil tani, radio, dan pupuk
/item use radio [amount] — percepat produksi ternak dan tanaman 6 jam per radio
/item use fertilizer [amount] — percepat produksi ternak dan tanaman 3 jam per pupuk
/sell <egg|milk|wool|wheat|corn|carrot> <amount|all> — jual hasil
/sell animal <animal> [amount] — jual ternak hidup di bawah harga beli
/sell meat <animal> [amount] — potong dan jual daging; ternak akan hilang

SEND
/send <username> gold <amount> — kirim koin ke akun terdaftar
/send <username> item <egg|milk|wool|wheat|corn|carrot|radio|fertilizer> <amount> — kirim item
/send <username> pet <chicken|cow|sheep|duck|goat> [amount] — kirim ternak

Pinjaman yang lewat tenggat mendapat peringatan dan blokir pinjaman baru selama 48 jam tanpa denda.`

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
