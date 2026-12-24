package controller

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"rpg-crawler/game"
	"rpg-crawler/service"
)

type Controller struct {
	telegram *service.Telegram
	game     *service.Game
}

func New(telegram *service.Telegram, game *service.Game) *Controller {
	return &Controller{telegram: telegram, game: game}
}

func (c *Controller) Run(ctx context.Context) error {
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
			log.Printf("get updates: %v", err)
			timer := time.NewTimer(2 * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
			continue
		}
		for _, update := range updates {
			offset = update.UpdateID + 1
			if err := c.handle(ctx, update.Message); err != nil {
				log.Printf("handle update %d: %v", update.UpdateID, err)
			}
		}
	}
}

func (c *Controller) handle(ctx context.Context, message *service.Message) error {
	if message == nil || message.From == nil || message.From.IsBot {
		return nil
	}
	fields := strings.Fields(message.Text)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return nil
	}
	command := strings.ToLower(strings.TrimPrefix(strings.SplitN(fields[0], "@", 2)[0], "/"))
	id := message.From.ID
	var response string
	var err error
	switch command {
	case "start", "register":
		player, created, err := c.game.CreatePlayer(ctx, id, message.From.FirstName)
		if err != nil {
			return err
		}
		if created {
			response = fmt.Sprintf("🧙 Selamat datang, %s! Karaktermu siap.\n\nStat awal: %d HP · %d ATK · %d DEF · %d gold · %d potion\n\nMulai petualangan dengan /dungeon.", player.Name, player.MaxHP, player.Attack, player.Defense, player.Gold, player.Potions)
		} else {
			response = fmt.Sprintf("Karaktermu sudah ada, %s. Lanjutkan dengan /hero atau /dungeon.", player.Name)
		}
	case "hero", "status":
		p, err := c.game.GetPlayer(ctx, id)
		if err != nil {
			return c.sendPlayerError(ctx, message, err)
		}
		response = heroText(p)
	case "dungeon":
		var outcome game.Outcome
		outcome, err = c.game.StartDungeon(ctx, id)
		if err != nil {
			return c.sendPlayerError(ctx, message, err)
		}
		response = outcomeText(outcome)
	case "attack":
		var outcome game.Outcome
		outcome, err = c.game.Attack(ctx, id)
		if err != nil {
			return c.sendPlayerError(ctx, message, err)
		}
		response = outcomeText(outcome)
	case "potion":
		var outcome game.Outcome
		outcome, err = c.game.UsePotion(ctx, id)
		if err != nil {
			return c.sendPlayerError(ctx, message, err)
		}
		response = outcomeText(outcome)
	case "escape":
		var outcome game.Outcome
		outcome, err = c.game.Escape(ctx, id)
		if err != nil {
			return c.sendPlayerError(ctx, message, err)
		}
		response = outcomeText(outcome)
	case "rest":
		var outcome game.Outcome
		outcome, err = c.game.Rest(ctx, id)
		if err != nil {
			return c.sendPlayerError(ctx, message, err)
		}
		response = outcomeText(outcome)
	case "help":
		response = helpText
	default:
		return nil
	}
	return c.telegram.SendMessage(ctx, message.Chat.ID, response)
}

func (c *Controller) sendPlayerError(ctx context.Context, message *service.Message, err error) error {
	if err == service.ErrPlayerNotFound {
		return c.telegram.SendMessage(ctx, message.Chat.ID, "Kamu belum punya karakter. Jalankan /start terlebih dulu.")
	}
	return err
}

func heroText(p game.Player) string {
	state := "Di luar dungeon"
	if p.Run.Active {
		state = fmt.Sprintf("Dungeon lantai %d · %s %d/%d HP", p.Run.Floor, p.Run.EnemyName, p.Run.EnemyHP, p.Run.EnemyMaxHP)
	}
	return fmt.Sprintf("🧙 %s · Level %d\nXP: %d/%d\n❤️ HP: %d/%d\n⚔️ ATK: %d · 🛡 DEF: %d\n🧪 Potion: %d · 🪙 Gold: %d\nLantai berikutnya: %d\nStatus: %s", p.Name, p.Level, p.XP, p.Level*30, p.HP, p.MaxHP, p.Attack, p.Defense, p.Potions, p.Gold, p.NextFloor, state)
}

func outcomeText(out game.Outcome) string {
	lines := make([]string, 0, len(out.Events)*2)
	for _, event := range out.Events {
		switch event.Type {
		case "run_active":
			lines = append(lines, fmt.Sprintf("Kamu masih berada di lantai %d. Musuh: %s (%d/%d HP). Gunakan /attack, /potion, atau /escape.", event.Floor, event.Name, event.HP, event.MaxHP))
		case "dungeon_entered":
			lines = append(lines, fmt.Sprintf("🚪 Kamu memasuki lantai %d.\n%s muncul! (%d HP)\n\nGunakan /attack untuk bertarung.", event.Floor, event.Name, event.HP))
		case "no_dungeon":
			lines = append(lines, "Belum ada dungeon aktif. Mulai dengan /dungeon.")
		case "attack_hit":
			lines = append(lines, fmt.Sprintf("⚔️ Kamu menyerang %s dan memberi %d damage.", event.Name, event.Damage))
		case "enemy_counter":
			lines = append(lines, fmt.Sprintf("%s membalas dan memberi %d damage.\nMusuh: %d/%d HP · Kamu: %d/%d HP", event.Name, event.Damage, event.EnemyHP, event.EnemyMaxHP, event.HP, event.MaxHP))
		case "enemy_defeated":
			lines = append(lines, fmt.Sprintf("🏆 %s dikalahkan! +%d XP, +%d gold.", event.Name, event.XP, event.Gold))
		case "level_up":
			lines = append(lines, fmt.Sprintf("✨ Level naik! Sekarang level %d. HP pulih penuh.", event.Level))
		case "next_floor":
			lines = append(lines, fmt.Sprintf("Lantai berikutnya: %d. Pakai /dungeon untuk lanjut.", event.Floor))
		case "player_fell":
			lines = append(lines, fmt.Sprintf("💀 HP kamu habis. Progres lantai kembali ke %d. Gunakan /rest untuk bangkit dengan 1 HP tanpa biaya.", event.Floor))
		case "player_died":
			lines = append(lines, fmt.Sprintf("💀 Kamu gugur di dungeon. Progres lantai kembali ke %d. Gunakan /rest untuk bangkit dengan 1 HP tanpa biaya.", event.Floor))
		case "player_dead":
			lines = append(lines, "Karaktermu sedang gugur. Gunakan /rest untuk bangkit sebelum masuk dungeon lagi.")
		case "revived":
			lines = append(lines, "✨ Kamu bangkit dengan 1 HP. Gunakan /rest lagi untuk memulihkan HP penuh dengan biaya 5 gold.")
		case "no_potion":
			lines = append(lines, "Kamu kehabisan potion.")
		case "full_hp":
			lines = append(lines, "HP kamu sudah penuh.")
		case "potion_used":
			lines = append(lines, fmt.Sprintf("🧪 Pulih %d HP. Sisa potion: %d.", event.Damage, event.Potions))
		case "not_in_dungeon":
			lines = append(lines, "Kamu sedang tidak berada di dungeon.")
		case "escaped":
			lines = append(lines, fmt.Sprintf("🏃 Kamu mundur dari dungeon. Lantai progres turun satu ke %d. HP dan gold tetap tersimpan.", event.Floor))
		case "cannot_rest_in_dungeon":
			lines = append(lines, "Kamu harus keluar dungeon dulu sebelum istirahat.")
		case "not_enough_gold":
			lines = append(lines, "Istirahat perlu 5 gold.")
		case "rested":
			lines = append(lines, "🏕️ Kamu beristirahat dan memulihkan HP penuh. Biaya: 5 gold.")
		}
	}
	return strings.Join(lines, "\n")
}

const helpText = `🗺️ RPG Crawler

/start — buat karakter
/hero — lihat status karakter
/dungeon — masuk atau lanjut ke lantai berikutnya
/attack — serang musuh; musuh membalas jika masih hidup
/potion — pulihkan HP (di dungeon musuh mendapat giliran)
/escape — mundur dari dungeon
/rest — pulihkan HP penuh dengan biaya 5 gold`
