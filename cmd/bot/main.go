package main

import (
	"log"
	"log/slog"
	"os"

	"github.com/heartmarshall/my-english-bot/internal/app"
	"github.com/heartmarshall/my-english-bot/internal/client"
	"github.com/heartmarshall/my-english-bot/internal/config"
	"github.com/joho/godotenv"
)

func main() {
	// Загружаем переменные из .env (игнорируем ошибку, если файла нет)
	_ = godotenv.Load()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
	slog.SetDefault(logger)

	// 1. Загружаем конфиг
	cfg := config.Load()
	logger.Info("config loaded", "backend_url", cfg.BackendURL)

	// 2. Создаем клиент к бэкенду
	backendClient := client.NewBackendClient(cfg.BackendURL, logger)

	// 3. Инициализируем бота
	bot, err := app.NewBot(cfg, backendClient, logger)
	if err != nil {
		log.Fatalf("failed to init bot: %v", err)
	}

	// 4. Запускаем
	bot.Start()
}
