package config

import (
	"log"
	"sync"

	"github.com/ilyakaznacheev/cleanenv"
	"github.com/joho/godotenv"
)

type Config struct {
	TgApiID       int    `env:"TG_API_ID"`
	TgApiHash     string `env:"TG_API_HASH"`
	TgBotToken    string `env:"TG_BOT_TOKEN"`
	TgPhoneNumber string `env:"TG_PHONE_NUMBER"`
	DB            struct {
		Host     string `env:"DB_HOST"`
		Port     string `env:"DB_PORT"`
		User     string `env:"DB_USER"`
		Password string `env:"DB_PASSWORD"`
		Name     string `env:"DB_NAME"`
	}
}

var (
	cfg  *Config
	once sync.Once
)

func MustLoadConfig() *Config {
	once.Do(func() {
		cfg = &Config{}
		err := godotenv.Load(".env")
		if err != nil {
			log.Fatalf("Failed to load config: %v", err)
		}
		err = cleanenv.ReadEnv(cfg)
		if err != nil {
			log.Fatalf("Failed to load config: %v", err)
		}
	})
	return cfg
}
