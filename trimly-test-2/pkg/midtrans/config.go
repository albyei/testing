package midtrans

import "os"

type Config struct {
	ServerKey    string
	ClientKey    string
	APIURL       string
	IsProduction bool
}

func GetConfig() *Config {
	return &Config{
		ServerKey:    os.Getenv("MIDTRANS_SERVER_KEY"),
		ClientKey:    os.Getenv("MIDTRANS_CLIENT_KEY"),
		APIURL:       getAPIURL(),
		IsProduction: os.Getenv("ENV") == "production",
	}
}

func getAPIURL() string {
	if os.Getenv("ENV") == "production" {
		return "https://api.midtrans.com/v2"
	}
	return "https://api.sandbox.midtrans.com/v2"
}
