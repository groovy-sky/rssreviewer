package newsletter

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/groovy-sky/reviewer/internal/classify"
	"github.com/groovy-sky/reviewer/internal/weeklyrss"
	"gopkg.in/yaml.v3"
)

func TestLoadConfigRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "newsletters.json")
	data := `{
  "newsletters": [{
    "id": "azure-weekly",
    "title": "Azure Weekly Digest",
    "sources": ["*"],
    "unexpected": true
  }]
}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadConfig(path)
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("error = %v", err)
	}
}

func TestGenerateDeduplicatesURLsMergesTagsAndIsDeterministic(t *testing.T) {
	root := t.TempDir()
	sharedURL := "https://example.com/updates/shared"
	alpha := weeklyrss.UpdateDocument{
		Title:     "Shared update",
		Date:      "2026-11-18T12:00:00Z",
		Status:    "ga",
		Tags:      []string{classify.AreaNetworking, "rss/alpha", "latency"},
		Summary:   "Alpha summary.",
		Comment:   "Alpha comment.",
		SourceURL: sharedURL,
	}
	zeta := weeklyrss.UpdateDocument{
		Title:     "Zeta version",
		Date:      "2026-11-19T12:00:00Z",
		Status:    "preview",
		Tags:      []string{classify.AreaSecurity, "rss/zeta", "regional"},
		Summary:   "Zeta summary.",
		Comment:   "Zeta comment.",
		SourceURL: sharedURL,
	}
	alphaRoot := filepath.Join(root, "alpha")
	zetaRoot := filepath.Join(root, "zeta")
	writeUpdate(t, alphaRoot, alpha)
	writeUpdate(t, zetaRoot, zeta)
	config := Config{Newsletters: []Newsletter{{
		ID:      "azure-weekly",
		Title:   "Azure Weekly Digest",
		Sources: []string{"*"},
	}}}
	outputDirectory := filepath.Join(root, "output")
	outputs, err := Generate(config, "2026-W47", outputDirectory, "", []Source{
		{Branch: "rss/zeta", Directory: zetaRoot},
		{Branch: "rss/alpha", Directory: alphaRoot},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(outputDirectory, "azure-weekly", "2026-W47.md")
	if !reflect.DeepEqual(outputs, []string{wantPath}) {
		t.Fatalf("outputs = %v, want %v", outputs, wantPath)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	const expected = `# Azure Weekly Digest

ISO week: ` + "`2026-W47`" + `

## Networking

### [Shared update](https://example.com/updates/shared)

- Status: ` + "`ga`" + `
- Tags: ` + "`Networking`, `rss/alpha`, `latency`, `Security`, `rss/zeta`, `regional`" + `
- Summary: Alpha summary.
- Comment: Alpha comment.
`
	if string(data) != expected {
		t.Fatalf("newsletter mismatch:\n--- got ---\n%s--- want ---\n%s", data, expected)
	}

	if _, err := Generate(config, "2026-W47", outputDirectory, "", []Source{
		{Branch: "rss/alpha", Directory: alphaRoot},
		{Branch: "rss/zeta", Directory: zetaRoot},
	}); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(data) {
		t.Fatal("newsletter output depends on source order")
	}
}

func TestGenerateWritesEmptyWeek(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	config := Config{Newsletters: []Newsletter{{
		ID:      "azure-weekly",
		Title:   "Azure Weekly Digest",
		Sources: []string{"*"},
	}}}
	outputs, err := Generate(
		config,
		"2026-W47",
		filepath.Join(root, "output"),
		"azure-weekly",
		[]Source{{Branch: "rss/empty", Directory: source}},
	)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(outputs[0])
	if err != nil {
		t.Fatal(err)
	}
	const expected = `# Azure Weekly Digest

ISO week: ` + "`2026-W47`" + `

_No updates were published for this newsletter during this week._
`
	if string(data) != expected {
		t.Fatalf("empty newsletter = %q", data)
	}
}

func TestGenerateRejectsMissingExplicitSource(t *testing.T) {
	root := t.TempDir()
	config := Config{Newsletters: []Newsletter{{
		ID:      "azure-weekly",
		Title:   "Azure Weekly Digest",
		Sources: []string{"rss/missing"},
	}}}
	_, err := Generate(
		config,
		"2026-W47",
		filepath.Join(root, "output"),
		"",
		[]Source{{Branch: "rss/other", Directory: root}},
	)
	if err == nil || !strings.Contains(err.Error(), "requires source rss/missing") {
		t.Fatalf("error = %v", err)
	}
}

func writeUpdate(t *testing.T, source string, document weeklyrss.UpdateDocument) {
	t.Helper()
	filename, err := weeklyrss.UpdateFilename(document.SourceURL)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(source, "content", "updates")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := yaml.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	data = append(append([]byte("---\n"), data...), []byte("---\n")...)
	if err := os.WriteFile(filepath.Join(root, filename), data, 0o644); err != nil {
		t.Fatal(err)
	}
}
