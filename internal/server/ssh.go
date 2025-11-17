package server

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
)

// SSHClient wraps an SSH connection
type SSHClient struct {
	client *ssh.Client
}

// Connect establishes an SSH connection to a server
func Connect(host string, port int, user, keyPath string) (*SSHClient, error) {
	if port == 0 {
		port = 22
	}

	// Load private key
	key, err := loadPrivateKey(keyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load private key: %w", err)
	}

	// Configure SSH client
	config := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(key),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // In production, use proper host key verification
	}

	// Connect to the server
	addr := fmt.Sprintf("%s:%d", host, port)
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s: %w", addr, err)
	}

	return &SSHClient{client: client}, nil
}

// RunCommand executes a command on the remote server
func (c *SSHClient) RunCommand(command string) (string, error) {
	session, err := c.client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()

	output, err := session.CombinedOutput(command)
	return string(output), err
}

// StreamCommand executes a command and streams its output
func (c *SSHClient) StreamCommand(command string, output io.Writer) error {
	session, err := c.client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	session.Stdout = output
	session.Stderr = output

	return session.Run(command)
}

// Close closes the SSH connection
func (c *SSHClient) Close() error {
	return c.client.Close()
}

// loadPrivateKey loads a private key from a file
func loadPrivateKey(keyPath string) (ssh.Signer, error) {
	// Expand home directory if needed
	if keyPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}

		// Try common SSH key names in order
		keyNames := []string{"id_ed25519", "id_ecdsa", "id_rsa", "id_dsa"}
		for _, keyName := range keyNames {
			keyPath = filepath.Join(home, ".ssh", keyName)
			if _, err := os.Stat(keyPath); err == nil {
				// Key file exists, try to use it
				break
			}
		}
	}

	if len(keyPath) >= 2 && keyPath[:2] == "~/" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		keyPath = filepath.Join(home, keyPath[2:])
	}

	key, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}

	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return nil, err
	}

	return signer, nil
}
