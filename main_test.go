package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewLoggerWritesToConsoleAndFile(t *testing.T) {
	var console bytes.Buffer
	logPath := filepath.Join(t.TempDir(), "logs", "app.log")
	logger, closer, err := newLogger(logPath, &console)
	if err != nil {
		t.Fatal(err)
	}

	logger.Info("test message", "key", "value")
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}

	fileOutput, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	for name, output := range map[string]string{
		"console": console.String(),
		"file":    string(fileOutput),
	} {
		if !strings.Contains(output, "test message") || !strings.Contains(output, "key=value") {
			t.Errorf("%s output = %q", name, output)
		}
	}
}

func TestListenAddress(t *testing.T) {
	t.Parallel()
	address, err := listenAddress(13005)
	if err != nil {
		t.Fatal(err)
	}
	if address != "0.0.0.0:13005" {
		t.Fatalf("address = %q", address)
	}
	for _, port := range []int{-1, 0, 65536} {
		if _, err := listenAddress(port); err == nil {
			t.Fatalf("port %d was accepted", port)
		}
	}
}
