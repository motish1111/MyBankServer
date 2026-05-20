package config

import (
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	Port        int    `mapstructure:"ACCOUNT_SERVICE_PORT"`
	LedgerDBDSN string `mapstructure:"LEDGER_DB_DSN"`
	LogLevel    string `mapstructure:"LOG_LEVEL"`
	AppEnv      string `mapstructure:"APP_ENV"`
}

func Load() *Config {
	v := viper.New()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	v.SetConfigFile(".env")
	_ = v.ReadInConfig()
	v.SetDefault("ACCOUNT_SERVICE_PORT", 8081)
	v.SetDefault("LOG_LEVEL", "info")
	v.SetDefault("APP_ENV", "development")
	_ = v.BindEnv("ACCOUNT_SERVICE_PORT")
	_ = v.BindEnv("LEDGER_DB_DSN")
	_ = v.BindEnv("LOG_LEVEL")
	_ = v.BindEnv("APP_ENV")

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		panic(err)
	}
	if cfg.LedgerDBDSN == "" {
		panic("LEDGER_DB_DSN is required")
	}
	return &cfg
}
