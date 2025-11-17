package tail

import (
	"bufio"
	"fmt"
	"io"

	"github.com/yourusername/dmon/internal/server"
)

// TailJournalctl tails the systemd journal on a remote server
func TailJournalctl(client *server.SSHClient, serverName string, output io.Writer) error {
	// Use journalctl to follow the system journal
	command := "journalctl -f --no-pager"

	_, err := client.RunCommand("which journalctl")
	if err != nil {
		return fmt.Errorf("journalctl not found on server %s", serverName)
	}

	// Create a new session for streaming
	return streamCommandWithPrefix(client, command, serverName, output)
}

// TailFile tails a specific file on a remote server
func TailFile(client *server.SSHClient, serverName, filePath string, output io.Writer) error {
	command := fmt.Sprintf("tail -f %s", filePath)
	return streamCommandWithPrefix(client, command, serverName, output)
}

// streamCommandWithPrefix executes a command and streams output with server name prefix
func streamCommandWithPrefix(client *server.SSHClient, command, prefix string, output io.Writer) error {
	// Execute the streaming command in a more controlled way
	r, w := io.Pipe()

	go func() {
		defer w.Close()
		// This will block and stream output
		client.StreamCommand(command, w)
	}()

	// Read and prefix each line
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		fmt.Fprintf(output, "[%s] %s\n", prefix, line)
	}

	return scanner.Err()
}
