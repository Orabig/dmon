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

// Context represents a named configuration context
type Context struct {
	Name string     `yaml:"name"`
	Logs []LogEntry `yaml:"logs"`
}

// Config represents the overall application configuration
type Config struct {
	ActiveContext string    `yaml:"active_context,omitempty"`
	Contexts      []Context `yaml:"contexts"`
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
			// Create default config with "default" context
			return &Config{
				ActiveContext: "default",
				Contexts: []Context{
					{Name: "default", Logs: []LogEntry{}},
				},
			}, nil
		}
		return nil, err
	}

	// Try to unmarshal as new format (with contexts)
	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	// Handle migration from old format (direct Logs array)
	// Old format check: if Contexts is empty but we have data
	if len(config.Contexts) == 0 && len(data) > 0 {
		// Try to unmarshal as old format
		var oldConfig struct {
			Logs []LogEntry `yaml:"logs"`
		}
		if err := yaml.Unmarshal(data, &oldConfig); err == nil && len(oldConfig.Logs) > 0 {
			// Migrate to new format with "default" context
			config = Config{
				ActiveContext: "default",
				Contexts: []Context{
					{Name: "default", Logs: oldConfig.Logs},
				},
			}
		}
	}

	// Ensure we have at least a default context
	if len(config.Contexts) == 0 {
		config.Contexts = []Context{{Name: "default", Logs: []LogEntry{}}}
	}

	// Set active context to default if not set
	if config.ActiveContext == "" {
		config.ActiveContext = "default"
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

// GetActiveContext returns the active context
func (c *Config) GetActiveContext() (*Context, error) {
	for i := range c.Contexts {
		if c.Contexts[i].Name == c.ActiveContext {
			return &c.Contexts[i], nil
		}
	}
	return nil, fmt.Errorf("active context '%s' not found", c.ActiveContext)
}

// GetLogs returns logs from the active context
func (c *Config) GetLogs() ([]LogEntry, error) {
	ctx, err := c.GetActiveContext()
	if err != nil {
		return nil, err
	}
	return ctx.Logs, nil
}

// AddLog adds a log entry to the active context
func (c *Config) AddLog(entry LogEntry) error {
	ctx, err := c.GetActiveContext()
	if err != nil {
		return err
	}

	// Check if key already exists
	for _, l := range ctx.Logs {
		if l.Key == entry.Key {
			return fmt.Errorf("entry '%s' already exists", entry.Key)
		}
	}

	ctx.Logs = append(ctx.Logs, entry)
	return nil
}

// RemoveLog removes a log entry by key from the active context
func (c *Config) RemoveLog(key string) error {
	ctx, err := c.GetActiveContext()
	if err != nil {
		return err
	}

	for i, l := range ctx.Logs {
		if l.Key == key {
			ctx.Logs = append(ctx.Logs[:i], ctx.Logs[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("entry '%s' not found", key)
}

// GetLog gets a log entry by key from the active context
func (c *Config) GetLog(key string) (*LogEntry, error) {
	ctx, err := c.GetActiveContext()
	if err != nil {
		return nil, err
	}

	for _, l := range ctx.Logs {
		if l.Key == key {
			return &l, nil
		}
	}
	return nil, fmt.Errorf("entry '%s' not found", key)
}

// AddContext creates a new context
func (c *Config) AddContext(name string) error {
	// Check if context already exists
	for _, ctx := range c.Contexts {
		if ctx.Name == name {
			return fmt.Errorf("context '%s' already exists", name)
		}
	}

	c.Contexts = append(c.Contexts, Context{
		Name: name,
		Logs: []LogEntry{},
	})
	return nil
}

// SwitchContext changes the active context
func (c *Config) SwitchContext(name string) error {
	// Check if context exists
	found := false
	for _, ctx := range c.Contexts {
		if ctx.Name == name {
			found = true
			break
		}
	}

	if !found {
		return fmt.Errorf("context '%s' not found", name)
	}

	c.ActiveContext = name
	return nil
}

// ListContexts returns all context names
func (c *Config) ListContexts() []string {
	names := make([]string, len(c.Contexts))
	for i, ctx := range c.Contexts {
		names[i] = ctx.Name
	}
	return names
}

// RemoveContext removes a context
func (c *Config) RemoveContext(name string) error {
	if name == "default" {
		return fmt.Errorf("cannot remove 'default' context")
	}

	for i, ctx := range c.Contexts {
		if ctx.Name == name {
			c.Contexts = append(c.Contexts[:i], c.Contexts[i+1:]...)

			// If we removed the active context, switch to default
			if c.ActiveContext == name {
				c.ActiveContext = "default"
			}
			return nil
		}
	}
	return fmt.Errorf("context '%s' not found", name)
}
