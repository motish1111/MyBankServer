package config

import (
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	Port                int    `mapstructure:"AUDIT_SERVICE_PORT"`
	LedgerDSN           string `mapstructure:"LEDGER_DB_DSN"`
	AuditDSN            string `mapstructure:"AUDIT_DB_DSN"`
	BatchSize           int    `mapstructure:"OUTBOX_BATCH_SIZE"`
	PollIntervalSeconds int    `mapstructure:"OUTBOX_POLL_INTERVAL_SECONDS"`
	LogLevel            string `mapstructure:"LOG_LEVEL"`
	AppEnv              string `mapstructure:"APP_ENV"`
}

func Load() *Config {
	v := viper.New()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	v.SetConfigFile(".env")
	_ = v.ReadInConfig()
	v.SetDefault("OUTBOX_BATCH_SIZE", 100)
	v.SetDefault("OUTBOX_POLL_INTERVAL_SECONDS", 30)
	v.SetDefault("AUDIT_SERVICE_PORT", 8083)
	v.SetDefault("APP_ENV", "development")
	_ = v.BindEnv("AUDIT_SERVICE_PORT")
	_ = v.BindEnv("LEDGER_DB_DSN")
	_ = v.BindEnv("AUDIT_DB_DSN")
	_ = v.BindEnv("OUTBOX_BATCH_SIZE")
	_ = v.BindEnv("OUTBOX_POLL_INTERVAL_SECONDS")
	_ = v.BindEnv("LOG_LEVEL")
	_ = v.BindEnv("APP_ENV")

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		panic(err)
	}
	if cfg.LedgerDSN == "" || cfg.AuditDSN == "" {
		panic("DB DSNs required")
	}
	return &cfg
}
