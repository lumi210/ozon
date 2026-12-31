package config

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	WatermarkFont                                                      string
	AIImageURL, AIImageKey, AIImageModel                               string
	AIImageRedrawModel, AIImageTranslateModel                          string
	Env, Address, Driver, DSN, RedisURL, RabbitURL, DataDir, PublicURL string
	JWTSecret, EncryptionKey                                           []byte
	Origins                                                            []string
	OzonURL, PerformanceURL, AIURL, AIKey, AIModel, SMSURL, SMSToken   string
	PaymentURL, PaymentToken, PaymentWebhookSecret                     string
	WebhookCIDRs                                                       []string
	RunWorker                                                          bool
	AdminAddress, AdminDSN                                             string
	AdminJWTSecret                                                     []byte
	AdminCIDRs                                                         []string
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
func Load() (Config, error) {
	c := Config{
		Env: env("APP_ENV", "local"), Address: env("HTTP_ADDR", "127.0.0.1:8080"),
		Driver: env("DB_DRIVER", "sqlite"), DSN: os.Getenv("DB_DSN"), DataDir: env("DATA_DIR", "data"),
		RedisURL: os.Getenv("REDIS_URL"), RabbitURL: os.Getenv("RABBITMQ_URL"),
		PublicURL:      env("PUBLIC_URL", "http://127.0.0.1:8080"),
		Origins:        strings.Split(env("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173"), ","),
		OzonURL:        env("OZON_BASE_URL", "https://api-seller.ozon.ru"),
		PerformanceURL: env("OZON_PERFORMANCE_URL", "https://api-performance.ozon.ru"),
		AIURL:          env("AI_BASE_URL", "https://api.deepseek.com"), AIKey: os.Getenv("AI_API_KEY"), AIModel: env("AI_MODEL", "deepseek-chat"),
		SMSURL: os.Getenv("SMS_GATEWAY_URL"), SMSToken: os.Getenv("SMS_GATEWAY_TOKEN"),
		PaymentURL: os.Getenv("PAYMENT_GATEWAY_URL"), PaymentToken: os.Getenv("PAYMENT_GATEWAY_TOKEN"), PaymentWebhookSecret: os.Getenv("PAYMENT_WEBHOOK_SECRET"),
		WebhookCIDRs: strings.FieldsFunc(os.Getenv("OZON_WEBHOOK_CIDRS"), func(r rune) bool { return r == ',' }),
		AdminAddress: env("ADMIN_HTTP_ADDR", "127.0.0.1:8081"), AdminDSN: os.Getenv("ADMIN_DB_DSN"),
		AdminCIDRs: strings.FieldsFunc(env("ADMIN_ALLOWED_CIDRS", "127.0.0.1/32,::1/128"), func(r rune) bool { return r == ',' }),
	}
	c.WatermarkFont = os.Getenv("WATERMARK_FONT_PATH")
	c.AIImageURL = env("AI_IMAGE_BASE_URL", "https://api.openai.com/v1")
	c.AIImageKey = os.Getenv("AI_IMAGE_API_KEY")
	c.AIImageModel = env("AI_IMAGE_MODEL", "gpt-image-2.5-sunburst")
	c.AIImageRedrawModel = env("AI_IMAGE_REDRAW_MODEL", c.AIImageModel)
	c.AIImageTranslateModel = env("AI_IMAGE_TRANSLATE_MODEL", c.AIImageModel)
	c.RunWorker, _ = strconv.ParseBool(env("RUN_WORKER", "true"))
	if err := os.MkdirAll(c.DataDir, 0700); err != nil {
		return c, err
	}
	var err error
	c.JWTSecret, err = secret("JWT_SECRET", filepath.Join(c.DataDir, "jwt.key"), c.Env == "local")
	if err != nil {
		return c, err
	}
	c.EncryptionKey, err = secret("ENCRYPTION_KEY", filepath.Join(c.DataDir, "encryption.key"), c.Env == "local")
	if err != nil {
		return c, err
	}
	if c.Driver == "sqlite" && c.DSN == "" {
		c.DSN = filepath.Join(c.DataDir, "erp.db")
	}
	if c.Env != "local" && (c.Driver != "mysql" || c.DSN == "" || c.RedisURL == "" || c.RabbitURL == "") {
		return c, fmt.Errorf("non-local environments require MySQL DB_DSN, REDIS_URL, RABBITMQ_URL")
	}
	if c.Env != "local" && strings.HasPrefix(c.PublicURL, "http:") {
		return c, fmt.Errorf("PUBLIC_URL must use HTTPS")
	}
	return c, nil
}

func secret(key, path string, local bool) ([]byte, error) {
	if value := os.Getenv(key); value != "" {
		decoded, err := base64.StdEncoding.DecodeString(value)
		if err != nil || len(decoded) != 32 {
			return nil, fmt.Errorf("%s must be a base64 encoded 32-byte key", key)
		}
		return decoded, nil
	}
	if !local {
		return nil, fmt.Errorf("%s is required", key)
	}
	if value, err := os.ReadFile(path); err == nil {
		if len(value) != 32 {
			return nil, fmt.Errorf("invalid local key file %s", path)
		}
		return value, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	if _, err = file.Write(value); err != nil {
		file.Close()
		return nil, err
	}
	return value, file.Close()
}

func AdminSettings(c *Config) error {
	var err error
	c.AdminJWTSecret, err = secret("ADMIN_JWT_SECRET", filepath.Join(c.DataDir, "admin-jwt.key"), c.Env == "local")
	if err != nil {
		return err
	}
	if c.AdminDSN == "" {
		if c.Env != "local" {
			return fmt.Errorf("ADMIN_DB_DSN is required")
		}
		c.AdminDSN = filepath.Join(c.DataDir, "admin.db")
	}
	return nil
}
