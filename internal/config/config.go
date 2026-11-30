package config

import (
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

const (
	DefaultTheme      = "serene-dawn"
	DefaultChatModel  = "gemini-3.5-flash-lite"
	DefaultEmbedModel = "gemini-embedding-001"
	DefaultVoiceKey   = "ctrl+t"
)

// Config holds user preferences and runtime configuration.
type Config struct {
	UserName     string `toml:"user_name"`
	Theme        string `toml:"theme"`
	GeminiAPIKey string `toml:"gemini_api_key"`
	ChatModel    string `toml:"chat_model"`
	EmbedModel   string `toml:"embed_model"`
	VoiceKey     string `toml:"voice_key"`
	NoSplash     bool   `toml:"no_splash"`

	// Runtime-resolved paths (not persisted)
	ConfigPath string `toml:"-"`
	DBPath     string `toml:"-"`
	DataDir    string `toml:"-"`
}

// DefaultConfig returns sensible zero-config defaults.
func DefaultConfig() *Config {
	return &Config{
		UserName:   defaultUserName(),
		Theme:      DefaultTheme,
		ChatModel:  DefaultChatModel,
		EmbedModel: DefaultEmbedModel,
		VoiceKey:   DefaultVoiceKey,
	}
}

func defaultUserName() string {
	for _, env := range []string{"USER", "USERNAME"} {
		if v := os.Getenv(env); v != "" {
			return v
		}
	}
	return "Friend"
}

// Paths resolves XDG-friendly config and data locations.
func Paths() (configPath, dataDir, dbPath string, err error) {
	cfgBase := os.Getenv("XDG_CONFIG_HOME")
	if cfgBase == "" {
		cfgBase, err = os.UserConfigDir()
		if err != nil {
			home, herr := os.UserHomeDir()
			if herr != nil {
				return "", "", "", herr
			}
			cfgBase = filepath.Join(home, ".config")
		}
	}

	dataBase := os.Getenv("XDG_DATA_HOME")
	if dataBase == "" {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", "", "", herr
		}
		dataBase = filepath.Join(home, ".local", "share")
	}

	cfgDir := filepath.Join(cfgBase, "mindmate")
	dataDir = filepath.Join(dataBase, "mindmate")
	configPath = filepath.Join(cfgDir, "config.toml")
	dbPath = filepath.Join(dataDir, "mindmate.db")
	return configPath, dataDir, dbPath, nil
}

// Load loads config from disk (auto-creating directories/defaults) and merges env vars.
func Load(customDBPath string) (*Config, error) {
	cfgPath, dataDir, dbPath, err := Paths()
	if err != nil {
		return nil, err
	}
	if customDBPath != "" {
		dbPath = customDBPath
		dataDir = filepath.Dir(customDBPath)
	}

	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}

	cfg := DefaultConfig()
	if _, statErr := os.Stat(cfgPath); statErr == nil {
		if _, decErr := toml.DecodeFile(cfgPath, cfg); decErr != nil {
			// Fall back to defaults if file is malformed, without crashing user startup.
			cfg = DefaultConfig()
		}
	}

	// Ensure non-empty defaults for any missing fields.
	if cfg.UserName == "" {
		cfg.UserName = defaultUserName()
	}
	if cfg.Theme == "" {
		cfg.Theme = DefaultTheme
	}
	if cfg.ChatModel == "" || cfg.ChatModel == "gemini-2.5-flash" {
		cfg.ChatModel = DefaultChatModel
	}
	if cfg.EmbedModel == "" {
		cfg.EmbedModel = DefaultEmbedModel
	}
	if cfg.VoiceKey == "" {
		cfg.VoiceKey = DefaultVoiceKey
	}

	// Environment variable takes precedence if set, enabling zero-config for devs.
	if envKey := os.Getenv("GEMINI_API_KEY"); envKey != "" {
		cfg.GeminiAPIKey = envKey
	} else if envKey := os.Getenv("GOOGLE_API_KEY"); envKey != "" && cfg.GeminiAPIKey == "" {
		cfg.GeminiAPIKey = envKey
	}

	cfg.ConfigPath = cfgPath
	cfg.DataDir = dataDir
	cfg.DBPath = dbPath

	return cfg, nil
}

// Save writes the configuration to disk with owner-only permissions (0600).
func (c *Config) Save() error {
	if c.ConfigPath == "" {
		cfgPath, _, _, err := Paths()
		if err != nil {
			return err
		}
		c.ConfigPath = cfgPath
	}
	if err := os.MkdirAll(filepath.Dir(c.ConfigPath), 0o700); err != nil {
		return err
	}

	f, err := os.OpenFile(c.ConfigPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := toml.NewEncoder(f)
	return enc.Encode(c)
}

// HasAPIKey returns true when a Gemini API key is configured.
func (c *Config) HasAPIKey() bool {
	return len(c.GeminiAPIKey) > 0
}
