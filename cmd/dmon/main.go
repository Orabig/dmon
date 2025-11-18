package main

import (
	"fmt"
	"os"
	"os/user"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/yourusername/dmon/internal/config"
	"github.com/yourusername/dmon/internal/server"
	"github.com/yourusername/dmon/internal/tui"
	"github.com/yourusername/dmon/pkg/tail"
)

func main() {
	if len(os.Args) == 1 {
		// Default: show logs from all configured servers
		runLogs()
		return
	}

	command := os.Args[1]

	switch command {
	case "add":
		if len(os.Args) < 3 {
			fmt.Println("Usage: dmon add <server:logfile>")
			fmt.Println("Example: dmon add server01                         # journalctl only")
			fmt.Println("Example: dmon add server01:/var/log/syslog         # specific file")
			fmt.Println("Example: dmon add 'server01:/var/log/nginx/*.log'  # wildcard pattern")
			os.Exit(1)
		}
		addLogEntry(os.Args[2])

	case "list":
		listServers()

	case "remove":
		if len(os.Args) < 3 {
			fmt.Println("Usage: dmon remove <server:logfile>")
			os.Exit(1)
		}
		removeLogEntry(os.Args[2])

	case "ctx", "context":
		handleContextCommand()

	default:
		fmt.Println("Unknown command:", command)
		fmt.Println("Available commands:")
		fmt.Println("  dmon              - Show logs from all configured sources")
		fmt.Println("  dmon add <key>    - Add a log source (server or server:logfile)")
		fmt.Println("  dmon list         - List all configured log sources")
		fmt.Println("  dmon remove <key> - Remove a log source")
		fmt.Println("  dmon ctx          - Manage contexts")
		os.Exit(1)
	}
}

func handleContextCommand() {
	if len(os.Args) < 3 {
		// List contexts
		listContexts()
		return
	}

	subCommand := os.Args[2]

	configPath, err := config.GetConfigPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting config path: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	switch subCommand {
	case "add":
		if len(os.Args) < 4 {
			fmt.Println("Usage: dmon ctx add <context-name>")
			os.Exit(1)
		}
		contextName := os.Args[3]

		if err := cfg.AddContext(contextName); err != nil {
			fmt.Fprintf(os.Stderr, "Error adding context: %v\n", err)
			os.Exit(1)
		}

		if err := config.Save(configPath, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "Error saving config: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("Context '%s' created successfully!\n", contextName)

	case "list":
		listContexts()

	case "remove", "rm":
		if len(os.Args) < 4 {
			fmt.Println("Usage: dmon ctx remove <context-name>")
			os.Exit(1)
		}
		contextName := os.Args[3]

		if err := cfg.RemoveContext(contextName); err != nil {
			fmt.Fprintf(os.Stderr, "Error removing context: %v\n", err)
			os.Exit(1)
		}

		if err := config.Save(configPath, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "Error saving config: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("Context '%s' removed successfully!\n", contextName)

	default:
		// Assume it's a context switch command
		contextName := subCommand

		if err := cfg.SwitchContext(contextName); err != nil {
			fmt.Fprintf(os.Stderr, "Error switching context: %v\n", err)
			os.Exit(1)
		}

		if err := config.Save(configPath, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "Error saving config: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("Switched to context '%s'\n", contextName)
	}
}

func listContexts() {
	configPath, err := config.GetConfigPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting config path: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	contexts := cfg.ListContexts()

	if len(contexts) == 0 {
		fmt.Println("No contexts configured.")
		return
	}

	fmt.Println("Available contexts:")
	for _, name := range contexts {
		if name == cfg.ActiveContext {
			fmt.Printf("  * %s (active)\n", name)
		} else {
			fmt.Printf("    %s\n", name)
		}
	}

	fmt.Println("\nContext management commands:")
	fmt.Println("  dmon ctx               - List all contexts")
	fmt.Println("  dmon ctx <name>        - Switch to context")
	fmt.Println("  dmon ctx add <name>    - Create new context")
	fmt.Println("  dmon ctx remove <name> - Remove context")
}

func addLogEntry(key string) {
	configPath, err := config.GetConfigPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting config path: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	// Get current user
	currentUser, err := user.Current()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting current user: %v\n", err)
		os.Exit(1)
	}

	// Parse the key: "server" or "server:/path/to/logfile"
	var serverName, logPattern string
	parts := splitKey(key)
	serverName = parts[0]
	if len(parts) > 1 {
		logPattern = parts[1]
	}

	// Check if pattern contains wildcard
	if logPattern != "" && containsWildcard(logPattern) {
		// Expand wildcard on remote server
		expandedFiles, err := expandWildcardOnServer(serverName, currentUser.Username, logPattern)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error expanding wildcard: %v\n", err)
			os.Exit(1)
		}

		if len(expandedFiles) == 0 {
			fmt.Printf("No files matched pattern: %s\n", logPattern)
			os.Exit(1)
		}

		// Add each expanded file
		added := 0
		for _, file := range expandedFiles {
			fileKey := serverName + ":" + file
			entry := config.LogEntry{
				Key:     fileKey,
				Server:  serverName,
				Host:    serverName,
				Port:    22,
				User:    currentUser.Username,
				KeyPath: "",
				LogFile: file,
			}

			if err := cfg.AddLog(entry); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
			} else {
				added++
				fmt.Printf("  + Added: %s\n", fileKey)
			}
		}

		if err := config.Save(configPath, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "Error saving config: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("\nSuccessfully added %d log source(s) from pattern '%s'\n", added, key)
	} else {
		// Single file or journalctl
		entry := config.LogEntry{
			Key:     key,
			Server:  serverName,
			Host:    serverName,
			Port:    22,
			User:    currentUser.Username,
			KeyPath: "",
			LogFile: logPattern,
		}

		if err := cfg.AddLog(entry); err != nil {
			fmt.Fprintf(os.Stderr, "Error adding log entry: %v\n", err)
			os.Exit(1)
		}

		if err := config.Save(configPath, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "Error saving config: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("Log entry '%s' added successfully!\n", key)
		if logPattern == "" {
			fmt.Println("  - Will monitor systemd journal (journalctl)")
		} else {
			fmt.Printf("  - Will monitor: %s\n", logPattern)
		}
	}
}

func containsWildcard(path string) bool {
	return containsAny(path, "*?[")
}

func containsAny(s, chars string) bool {
	for _, c := range chars {
		for _, sc := range s {
			if c == sc {
				return true
			}
		}
	}
	return false
}

func expandWildcardOnServer(serverName, username, pattern string) ([]string, error) {
	// Connect to server to expand wildcard
	client, err := server.Connect(serverName, 22, username, "")
	if err != nil {
		return nil, fmt.Errorf("failed to connect to server: %w", err)
	}
	defer client.Close()

	// Use shell globbing to expand pattern
	// Use printf to handle filenames with spaces or special characters
	cmd := fmt.Sprintf("printf '%%s\\n' %s 2>/dev/null", pattern)
	output, err := client.RunCommand(cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to expand pattern: %w", err)
	}

	// Parse output - one file per line
	lines := []string{}
	for _, line := range splitLines(output) {
		trimmed := trimSpace(line)
		if trimmed != "" && trimmed != pattern {
			lines = append(lines, trimmed)
		}
	}

	return lines, nil
}

func splitLines(s string) []string {
	lines := []string{}
	current := ""
	for _, c := range s {
		if c == '\n' {
			lines = append(lines, current)
			current = ""
		} else {
			current += string(c)
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}

func trimSpace(s string) string {
	start := 0
	end := len(s)

	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}

	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}

	return s[start:end]
}

func splitKey(key string) []string {
	// Split on first ":"
	for i, c := range key {
		if c == ':' {
			return []string{key[:i], key[i+1:]}
		}
	}
	return []string{key}
}

func listServers() {
	configPath, err := config.GetConfigPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting config path: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	logs, err := cfg.GetLogs()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting logs: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Context: %s\n\n", cfg.ActiveContext)

	if len(logs) == 0 {
		fmt.Println("No log sources configured in this context.")
		fmt.Println("Add a log source with: dmon add <server:logfile>")
		return
	}

	// Group by server
	serverLogs := make(map[string][]config.LogEntry)
	for _, log := range logs {
		serverLogs[log.Server] = append(serverLogs[log.Server], log)
	}

	fmt.Println("Configured log sources:")
	for server, logs := range serverLogs {
		fmt.Printf("\n  Server: %s (%s@%s:%d)\n", server, logs[0].User, logs[0].Host, logs[0].Port)
		for _, log := range logs {
			if log.LogFile == "" {
				fmt.Printf("    - %s (journalctl)\n", log.Key)
			} else {
				fmt.Printf("    - %s → %s\n", log.Key, log.LogFile)
			}
		}
	}
}

func removeLogEntry(key string) {
	configPath, err := config.GetConfigPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting config path: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	if err := cfg.RemoveLog(key); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if err := config.Save(configPath, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving config: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Log entry '%s' removed successfully!\n", key)
}

func runLogs() {
	configPath, err := config.GetConfigPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting config path: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	logs, err := cfg.GetLogs()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting logs: %v\n", err)
		os.Exit(1)
	}

	if len(logs) == 0 {
		fmt.Printf("No log sources configured in context '%s'.\n", cfg.ActiveContext)
		fmt.Println("Add a log source with: dmon add <server:logfile>")
		os.Exit(1)
	}

	// Create TUI model
	model := tui.NewModel()
	logChannel := model.GetLogChannel()

	// Start log collection in background
	var wg sync.WaitGroup

	// Group logs by server to reuse SSH connections
	serverLogs := make(map[string][]config.LogEntry)
	for _, log := range logs {
		serverLogs[log.Server] = append(serverLogs[log.Server], log)
	}

	for serverName, logs := range serverLogs {
		wg.Add(1)
		go func(serverName string, entries []config.LogEntry) {
			defer wg.Done()

			// Use first entry for connection details
			first := entries[0]

			client, err := server.Connect(first.Host, first.Port, first.User, first.KeyPath)
			if err != nil {
				logChannel <- tui.LogLine{
					Source: "dmon",
					Text:   fmt.Sprintf("Error connecting to %s: %v", serverName, err),
				}
				return
			}
			defer client.Close()

			logChannel <- tui.LogLine{
				Source: "dmon",
				Text:   fmt.Sprintf("Connected to %s", serverName),
			}

			// Start a goroutine for each log entry on this server
			var serverWg sync.WaitGroup
			for _, entry := range entries {
				serverWg.Add(1)
				go func(e config.LogEntry) {
					defer serverWg.Done()

					// Create a custom writer that sends to the log channel
					writer := &channelWriter{
						source:  e.Key,
						channel: logChannel,
					}

					if e.LogFile == "" {
						// Use journalctl
						if err := tail.TailJournalctl(client, e.Key, writer); err != nil {
							logChannel <- tui.LogLine{
								Source: "dmon",
								Text:   fmt.Sprintf("Error tailing journalctl on %s: %v", e.Key, err),
							}
						}
					} else {
						// Tail specific file
						if err := tail.TailFile(client, e.Key, e.LogFile, writer); err != nil {
							logChannel <- tui.LogLine{
								Source: "dmon",
								Text:   fmt.Sprintf("Error tailing %s: %v", e.Key, err),
							}
						}
					}
				}(entry)
			}

			serverWg.Wait()
		}(serverName, logs)
	}

	// Run the TUI
	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}
}

// channelWriter is an io.Writer that sends log lines to a channel
type channelWriter struct {
	source  string
	channel chan<- tui.LogLine
	buffer  []byte
}

func (cw *channelWriter) Write(p []byte) (n int, err error) {
	cw.buffer = append(cw.buffer, p...)

	// Process complete lines
	for {
		idx := -1
		for i, b := range cw.buffer {
			if b == '\n' {
				idx = i
				break
			}
		}

		if idx == -1 {
			break
		}

		line := string(cw.buffer[:idx])
		cw.buffer = cw.buffer[idx+1:]

		// Remove the [source] prefix that tail adds, we'll use our own
		if len(line) > 0 && line[0] == '[' {
			endBracket := -1
			for i, c := range line {
				if c == ']' {
					endBracket = i
					break
				}
			}
			if endBracket != -1 && endBracket+2 < len(line) {
				line = line[endBracket+2:]
			}
		}

		cw.channel <- tui.LogLine{
			Source: cw.source,
			Text:   line,
		}
	}

	return len(p), nil
}
