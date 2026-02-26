package config

import "os"

// Config holds all configuration loaded from environment variables.
// In production these come from AWS Parameter Store / Secrets Manager.
// Locally they are loaded from a .env file (or exported in the shell).
type Config struct {
	Port    string
	Env     string // "local" | "production"

	// AWS / DynamoDB
	AWSRegion        string
	DynamoDBEndpoint string // empty → use real AWS endpoint
	TableName        string

	// Discord OAuth2
	DiscordClientID     string
	DiscordClientSecret string
	DiscordRedirectURI  string

	// Riot Games API
	RiotAPIKey string

	// HTTP sessions
	SessionSecret string
}

// Load reads config from environment variables with sane defaults for
// local development.
func Load() *Config {
	return &Config{
		Port: getEnv("PORT", "8080"),
		Env:  getEnv("ENV", "local"),

		AWSRegion:        getEnv("AWS_REGION", "us-east-1"),
		DynamoDBEndpoint: getEnv("DYNAMO_ENDPOINT", "http://localhost:8000"),
		TableName:        getEnv("DYNAMO_TABLE", "bio-gg"),

		DiscordClientID:     getEnv("DISCORD_CLIENT_ID", ""),
		DiscordClientSecret: getEnv("DISCORD_CLIENT_SECRET", ""),
		DiscordRedirectURI:  getEnv("DISCORD_REDIRECT_URI", "http://localhost:8080/auth/discord/callback"),

		RiotAPIKey: getEnv("RIOT_API_KEY", ""),

		SessionSecret: getEnv("SESSION_SECRET", "change-me-in-production"),
	}
}

func getEnv(key, defaultVal string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return defaultVal
}
