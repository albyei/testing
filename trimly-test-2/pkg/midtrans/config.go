package midtrans

import (
	"errors"
	"os"
)

type MidtransConfig struct {
	ServerKey    string
	ClientKey    string
	APIURL       string // "https://app.sandbox.midtrans.com/snap/v1" or production
	IsProduction bool
}

type Config struct {
	Midtrans MidtransConfig
}

func LoadConfig() *Config {
	serverKey := os.Getenv("MIDTRANS_SERVER_KEY")
	clientKey := os.Getenv("MIDTRANS_CLIENT_KEY")
	isProduction := os.Getenv("MIDTRANS_PRODUCTION") == "true"

	apiURL := "https://app.sandbox.midtrans.com/snap/v1"
	if isProduction {
		apiURL = "https://app.midtrans.com/snap/v1"
	}

	return &Config{
		Midtrans: MidtransConfig{
			ServerKey:    serverKey,
			ClientKey:    clientKey,
			APIURL:       apiURL,
			IsProduction: isProduction,
		},
	}
}

func (c *Config) Validate() error {
	if c.Midtrans.ServerKey == "" {
		return errors.New("MIDTRANS_SERVER_KEY is required")
	}
	if c.Midtrans.ClientKey == "" {
		return errors.New("MIDTRANS_CLIENT_KEY is required")
	}
	return nil
}
