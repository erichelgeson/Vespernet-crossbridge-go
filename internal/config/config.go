// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

const (
	AppName        = "crossbridge"
	ConfigFileName = "config.json"
)

// Config holds the main bridge configuration (matches bridge-config.json)
type Config struct {
	Username          string  `json:"username"`
	Password          string  `json:"password"`
	ServerHost        string  `json:"server_host"`
	ServerPort        int     `json:"server_port"`
	Device            string  `json:"device"`
	BaudRate          int     `json:"baud_rate"`
	ConnectSpeed      int     `json:"connect_speed"`
	EmulateModem      bool    `json:"emulate_modem"`
	InactivityTimeout int     `json:"inactivity_timeout"`
	ConnectionRetries int     `json:"connection_retries"`
	Debug             bool    `json:"debug"`
	LogFile           string  `json:"log_file"`
	PlaySounds        bool    `json:"play_sounds"`    // Play modem sounds during dialing
	SoundVolume       float64 `json:"sound_volume"`   // Volume for modem sounds (0.0 to 1.0)
}

// BridgeConfig holds runtime configuration for the bridge
type BridgeConfig struct {
	Config                  *Config
	BufferSize              int
	ReadTimeout             float64
	WriteTimeout            float64
	HeartbeatInterval       float64
	ConnectionCheckInterval float64
	MaxConcurrentConns      int
	EnableFlowControl       bool
	EnableCompression       bool
}

// DefaultConfig returns a Config with default values
func DefaultConfig() *Config {
	return &Config{
		ServerHost:        "5.75.159.139",
		ServerPort:        6060,
		BaudRate:          115200,
		ConnectSpeed:      33600,
		EmulateModem:      true,
		InactivityTimeout: 300,
		ConnectionRetries: 3,
		LogFile:           "crossbridge.log",
		PlaySounds:        true,
		SoundVolume:       0.7,
	}
}

// DefaultBridgeConfig returns a BridgeConfig with default runtime settings
func DefaultBridgeConfig(cfg *Config) *BridgeConfig {
	return &BridgeConfig{
		Config:                  cfg,
		BufferSize:              16384,
		ReadTimeout:             0.1,
		WriteTimeout:            5.0,
		HeartbeatInterval:       30.0,
		ConnectionCheckInterval: 5.0,
		MaxConcurrentConns:      10,
		EnableFlowControl:       true,
		EnableCompression:       false,
	}
}

// LoadConfig reads configuration from a JSON file
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// SaveConfig writes configuration to a JSON file
func SaveConfig(path string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

// IsWindows returns true if running on Windows
func IsWindows() bool {
	return runtime.GOOS == "windows"
}

// IsDarwin returns true if running on macOS
func IsDarwin() bool {
	return runtime.GOOS == "darwin"
}

// IsLinux returns true if running on Linux
func IsLinux() bool {
	return runtime.GOOS == "linux"
}

// GetConfigDir returns the system config directory for the app
func GetConfigDir() (string, error) {
	var baseDir string

	switch runtime.GOOS {
	case "windows":
		// Windows: %APPDATA%\crossbridge
		baseDir = os.Getenv("APPDATA")
		if baseDir == "" {
			baseDir = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
		}
	case "darwin":
		// macOS: ~/Library/Application Support/crossbridge
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		baseDir = filepath.Join(home, "Library", "Application Support")
	default:
		// Linux/Unix: ~/.local/share/crossbridge
		baseDir = os.Getenv("XDG_DATA_HOME")
		if baseDir == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			baseDir = filepath.Join(home, ".local", "share")
		}
	}

	return filepath.Join(baseDir, AppName), nil
}

// GetDefaultConfigPath returns the default config file path
func GetDefaultConfigPath() (string, error) {
	configDir, err := GetConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, ConfigFileName), nil
}

// EnsureConfigDir creates the config directory if it doesn't exist
func EnsureConfigDir() error {
	configDir, err := GetConfigDir()
	if err != nil {
		return err
	}
	return os.MkdirAll(configDir, 0755)
}

// LoadOrCreateConfig loads config from path, or creates default if it doesn't exist
func LoadOrCreateConfig(path string) (*Config, error) {
	// Try to load existing config
	cfg, err := LoadConfig(path)
	if err == nil {
		return cfg, nil
	}

	// If file doesn't exist, create default config
	if os.IsNotExist(err) {
		cfg = DefaultConfig()

		// Ensure directory exists
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return cfg, nil // Return default config even if we can't save
		}

		// Save default config
		if saveErr := SaveConfig(path, cfg); saveErr != nil {
			// Log but don't fail - return default config
			return cfg, nil
		}

		return cfg, nil
	}

	// Other error - return it
	return nil, err
}
