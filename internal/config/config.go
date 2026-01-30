package config

import (
	"log"

	"github.com/ilyakaznacheev/cleanenv"
)

type Config struct {
	TelegramToken string `env:"TELEGRAM_BOT_TOKEN" env-required:"true"`
	BackendURL    string `env:"BACKEND_URL" env-default:"http://localhost:8080/query"`
	// Для безопасности в будущем можно добавить API Key
	// APIKey        string `env:"API_KEY"`
}

func Load() *Config {
	var cfg Config
	if err := cleanenv.ReadEnv(&cfg); err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	return &cfg
}
