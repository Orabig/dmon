package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// LogEntry represents a single log source (server + optional log file)
type LogEntry struct {
	Key     string `yaml:"key"`      // Unique key: "server:logfile" or "server" for journalctl
	Server  string `yaml:"server"`   // Server hostname
	Host    string `yaml:"host"`     // Actual host (can be different from server name)
	Port    int    `yaml:"port,omitempty"`
	User    string `yaml:"user"`
	KeyPath string `yaml:"key_path,omitempty"`
	LogFile string `yaml:"log_file,omitempty"` // Empty means journalctl
}

// Config represents the overall application configuration
type Config struct {
	Logs []LogEntry `yaml:"logs"`
}

// GetConfigPath returns the path to the config file
func GetConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "dmon", "config.yaml"), nil
}

// Load loads configuration from a YAML file
func Load(filename string) (*Config, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{Logs: []LogEntry{}}, nil
		}
		return nil, err
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	return &config, nil
}

// Save saves configuration to a YAML file
func Save(filename string, config *Config) error {
	// Create directory if it doesn't exist
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	data, err := yaml.Marshal(config)
	if err != nil {
		return err
	}

	return os.WriteFile(filename, data, 0644)
}

// AddLog adds a log entry to the configuration
func (c *Config) AddLog(entry LogEntry) error {
	// Check if key already exists
	for _, l := range c.Logs {
		if l.Key == entry.Key {
			return fmt.Errorf("entry '%s' already exists", entry.Key)
		}
	}

	c.Logs = append(c.Logs, entry)
	return nil
}

// RemoveLog removes a log entry by key
func (c *Config) RemoveLog(key string) error {
	for i, l := range c.Logs {
		if l.Key == key {
			c.Logs = append(c.Logs[:i], c.Logs[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("entry '%s' not found", key)
}

// GetLog gets a log entry by key
func (c *Config) GetLog(key string) (*LogEntry, error) {
	for _, l := range c.Logs {
		if l.Key == key {
			return &l, nil
		}
	}
	return nil, fmt.Errorf("entry '%s' not found", key)
}
