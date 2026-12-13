package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunGeneratesConfiguredNewsletters(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, "newsletters.json")
	config := `{"newsletters":[{"id":"weekly","title":"Weekly","sources":["*"]}]}`
	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "output")
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--config", configPath,
		"--week", "2026-W47",
		"--output-dir", output,
		"--source", "rss/feed=" + source,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, stderr.String())
	}
	path := filepath.Join(output, "weekly", "2026-W47.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "# Weekly") ||
		!strings.Contains(stdout.String(), "wrote "+path) {
		t.Fatalf("stdout = %q, data = %q", stdout.String(), data)
	}
}

func TestRunRequiresSource(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--week", "2026-W47",
		"--output-dir", "output",
	}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "--source") {
		t.Fatalf("code = %d, stderr = %q", code, stderr.String())
	}
}
