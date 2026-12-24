package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"rpg-crawler/auth"
	"rpg-crawler/config"
	"rpg-crawler/controller"
	"rpg-crawler/repository"
	"rpg-crawler/service"

	_ "github.com/joho/godotenv/autoload"
)

// @title RPG Crawler API
// @version 1.0
// @description REST API for the RPG Crawler Telegram Mini App.
// @BasePath /

func main() {
	token := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if token == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	dbCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	client, db, err := config.ConnectMongo(dbCtx)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := client.Disconnect(context.Background()); err != nil {
			log.Printf("disconnect MongoDB: %v", err)
		}
	}()
	players := repository.NewMongoPlayers(db)
	game := service.NewGame(players, nil)
	if err := game.EnsureIndexes(dbCtx); err != nil {
		log.Fatalf("ensure indexes: %v", err)
	}
	api := controller.NewAPIRouter(game, auth.NewTelegramInitDataValidator(token, 24*time.Hour), splitOrigins(os.Getenv("APP_ALLOWED_ORIGINS")))
	apiAddr := strings.TrimSpace(os.Getenv("API_ADDR"))
	if apiAddr == "" {
		apiAddr = ":8080"
	}
	server := &http.Server{Addr: apiAddr, Handler: api, ReadHeaderTimeout: 5 * time.Second}
	serverErrors := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()
	log.Printf("RPG API listening on %s", apiAddr)
	bot := service.NewTelegram(token)
	app := controller.New(bot, game)
	botErrors := make(chan error, 1)
	go func() { botErrors <- app.Run(ctx) }()

	select {
	case err := <-serverErrors:
		stop()
		log.Printf("API server failed: %v", err)
	case err := <-botErrors:
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("Telegram bot stopped: %v", err)
		}
		stop()
	case <-ctx.Done():
	}
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shut down API server: %v", err)
	}
}

func splitOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		if origin := strings.TrimSpace(part); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}
