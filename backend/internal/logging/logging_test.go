package logging

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestNewUsesJSONOutsideDevelopment(t *testing.T) {
	var output bytes.Buffer
	New("production", &output).Info("server started", "port", 8080)

	var entry map[string]any
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatalf("log should be valid JSON: %v", err)
	}
	if entry["msg"] != "server started" || entry["port"] != float64(8080) {
		t.Fatalf("unexpected structured log: %#v", entry)
	}
}

func TestNewUsesReadableTextInDevelopment(t *testing.T) {
	var output bytes.Buffer
	New("development", &output).Info("server started", "port", 8080)

	if strings.Contains(output.String(), `"msg":"server started"`) || !strings.Contains(output.String(), "server started") {
		t.Fatalf("expected readable local log, got %q", output.String())
	}
}
