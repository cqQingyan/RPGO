package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"rpbackend/internal/domain"
)

// Config describes the backend runtime settings.
type Config struct {
	Environment       string
	ServerName        string
	HTTPAddr          string
	AdminAPIKey       string
	AuthSecret        string
	MongoURI          string
	MongoDatabase     string
	FrontendDistDir   string
	RequestTimeout    time.Duration
	MongoTimeout      time.Duration
	LLMProvider       string
	LLMBaseURL        string
	LLMAPIKey         string
	LLMModel          string
	VlakunBaseURL     string
	MaxRoomCharacters int
	CORSAllowAll      bool
	WebhookURLs       string
	RAGChunkSize      int
	RAGChunkOverlap   int
	RAGChunkStrategy  string
	RAGEmbedder       string
	SwarmStrategy     string
	SwarmMemoryInterval int
}

// Load reads configuration from environment variables and applies safe defaults.
func Load() Config {
	cfg := Config{
		Environment:       getEnv("APP_ENV", "development"),
		ServerName:        getEnv("SERVER_NAME", "rp-backend"),
		HTTPAddr:          getEnv("HTTP_ADDR", ":8088"),
		AdminAPIKey:       getEnv("ADMIN_API_KEY", ""),
		AuthSecret:        getEnv("AUTH_SECRET", "rpbackend-dev-secret"),
		MongoURI:          getEnv("MONGO_URI", ""),
		MongoDatabase:     getEnv("MONGO_DB", "rpbackend"),
		FrontendDistDir:   getEnv("FRONTEND_DIST_DIR", "frontend/dist"),
		RequestTimeout:    getDurationEnv("REQUEST_TIMEOUT", 30*time.Second),
		MongoTimeout:      getDurationEnv("MONGO_TIMEOUT", 10*time.Second),
		LLMProvider:       strings.ToLower(getEnv("LLM_PROVIDER", "mock")),
		LLMBaseURL:        getEnv("LLM_BASE_URL", ""),
		LLMAPIKey:         getEnv("LLM_API_KEY", ""),
		LLMModel:          getEnv("LLM_MODEL", "gpt-4o-mini"),
		VlakunBaseURL:     getEnv("VLAKUN_BASE_URL", ""),
		MaxRoomCharacters: getIntEnv("MAX_ROOM_CHARACTERS", domain.DefaultRoomMaxCharacters),
		CORSAllowAll:      getBoolEnv("CORS_ALLOW_ALL", true),
		WebhookURLs:       getEnv("WEBHOOK_URLS", ""),
		RAGChunkSize:        getIntEnv("RAG_CHUNK_SIZE", 400),
		RAGChunkOverlap:     getIntEnv("RAG_CHUNK_OVERLAP", 80),
		RAGChunkStrategy:    getEnv("RAG_CHUNK_STRATEGY", "fixed"),
		RAGEmbedder:         getEnv("RAG_EMBEDDER", "bag-of-words"),
		SwarmStrategy:       getEnv("SWARM_STRATEGY", "round_robin"),
		SwarmMemoryInterval: getIntEnv("SWARM_MEMORY_INTERVAL", 3),
	}

	if cfg.MaxRoomCharacters <= 0 || cfg.MaxRoomCharacters > domain.DefaultRoomMaxCharacters {
		cfg.MaxRoomCharacters = domain.DefaultRoomMaxCharacters
	}
	if cfg.RAGChunkSize < 100 {
		cfg.RAGChunkSize = 400
	}
	if cfg.RAGChunkOverlap < 0 || cfg.RAGChunkOverlap >= cfg.RAGChunkSize {
		cfg.RAGChunkOverlap = cfg.RAGChunkSize / 5
	}

	if cfg.LLMBaseURL == "" && cfg.VlakunBaseURL != "" {
		cfg.LLMBaseURL = cfg.VlakunBaseURL
		if cfg.LLMProvider == "mock" {
			cfg.LLMProvider = "openai-compatible"
		}
	}

	return cfg
}

func getEnv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func getIntEnv(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getBoolEnv(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getDurationEnv(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}
