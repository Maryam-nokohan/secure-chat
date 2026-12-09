package configs

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
	"github.com/maryam-nokohan/secure-chat/pkg"
)

func Load() (*Config, error) {
	pkg.LogInfo("Loading configuration...")

	if err := godotenv.Load(); err != nil {
		if os.IsNotExist(err) {
			pkg.LogInfo(".env file not found, relying on process environment (expected in containers)")
		} else {
			return nil, fmt.Errorf("failed to load .env: %w", err)
		}
	}
	cfg := &Config{
		DBUser:             os.Getenv("DB_USER"),
		DBPassword:         os.Getenv("DB_PASSWORD"),
		DBHost:             os.Getenv("DB_HOST"),
		DBPort:             os.Getenv("DB_PORT"),
		DBName:             os.Getenv("DB_NAME"),
		RedisURL:           os.Getenv("REDIS_URL"),
		NatsURL:            os.Getenv("NATS_URL"),
		JWTSecret:          os.Getenv("JWT_SECRET"),
		CSRFSecrete:        os.Getenv("CSRF_SECRET"),
		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		GoogleCallbackURL:  os.Getenv("GOOGLE_CALLBACK_URL"),
		CacheEncryptionKey: os.Getenv("CACHE_ENCRYPTION_KEY"),
		S3Bucket:           os.Getenv("STORAGE_S3_BUCKET"),
		S3Region:           os.Getenv("STORAGE_S3_REGION"),
		S3AccessKeyID:      os.Getenv("STORAGE_S3_ACCESS_KEY_ID"),
		S3SecretAccessKey:  os.Getenv("STORAGE_S3_SECRET_ACCESS_KEY"),
		S3Endpoint:         os.Getenv("STORAGE_S3_ENDPOINT"),
		S3UsePathStyle:     os.Getenv("STORAGE_S3_USE_PATH_STYLE") == "true",
		S3PublicEndpoint:   os.Getenv("STORAGE_S3_PUBLIC_ENDPOINT"),
		SMTPHost:           os.Getenv("SMTP_HOST"),
		SMTPPort:           os.Getenv("SMTP_PORT"),
		SMTPUsername:       os.Getenv("SMTP_USERNAME"),
		SMTPPassword:       os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:           os.Getenv("SMTP_FROM"),
		TURNURLs:           os.Getenv("TURN_URLS"),
		TURNSecret:         os.Getenv("TURN_SECRET"),
	}

	cfg.DSN = fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=disable",
		cfg.DBHost,
		cfg.DBUser,
		cfg.DBPassword,
		cfg.DBName,
		cfg.DBPort,
	)

	return cfg, nil
}