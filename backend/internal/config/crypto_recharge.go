package config

import "github.com/spf13/viper"

// CryptoRechargeConfig is opt-in and independent of legacy payment channels.
type CryptoRechargeConfig struct {
	Enabled         bool   `mapstructure:"enabled"`
	AcceptingOrders bool   `mapstructure:"accepting_orders"`
	Addresses       string `mapstructure:"addresses" json:"-"`
	PilotUserIDs    string `mapstructure:"pilot_user_ids" json:"-"`
	OKXHost         string `mapstructure:"okx_host"`
	OKXAPIKey       string `mapstructure:"okx_api_key" json:"-"`
	OKXSecret       string `mapstructure:"okx_secret" json:"-"`
	OKXPassphrase   string `mapstructure:"okx_passphrase" json:"-"`
	CoinGeckoAPIKey string `mapstructure:"coingecko_api_key" json:"-"`
}

func setCryptoRechargeDefaults() {
	const prefix = "crypto_recharge."
	viper.SetDefault(prefix+"enabled", false)
	viper.SetDefault(prefix+"accepting_orders", false)
	for _, key := range []string{"addresses", "pilot_user_ids", "okx_host", "okx_api_key", "okx_secret", "okx_passphrase", "coingecko_api_key"} {
		viper.SetDefault(prefix+key, "")
	}
}
