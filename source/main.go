package main

import (
	"context"
	"errors"
	"log"
	"os/signal"
	"syscall"
	"time"

	"dice-bot-telegram/config"
	"dice-bot-telegram/controller"
	"dice-bot-telegram/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	mongoManager, err := config.GetMongoInstance()
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := mongoManager.Close(); err != nil {
			log.Printf("close MongoDB connection: %v", err)
		}
	}()

	wallet := service.NewWalletService(mongoManager)
	indexCtx, cancelIndex := context.WithTimeout(context.Background(), 10*time.Second)
	if err := wallet.EnsureIndexes(indexCtx); err != nil {
		cancelIndex()
		log.Fatal(err)
	}
	cancelIndex()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	bot := controller.NewTelegramController(cfg.TelegramBotToken, wallet)
	if err := bot.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
