package newsletter

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/groovy-sky/reviewer/internal/weeklyrss"
)

type InputError struct {
	Message string
	Err     error
}

func (e *InputError) Error() string {
	return e.Message
}

func (e *InputError) Unwrap() error {
	return e.Err
}

type Source struct {
	Branch    string
	Directory string
}

func Generate(
	config Config,
	week, outputDirectory, newsletterID string,
	sources []Source,
) ([]string, error) {
	if _, _, err := weeklyrss.ParseWeek(week); err != nil {
		return nil, err
	}
	if err := validateConfig(config); err != nil {
		return nil, err
	}
	outputDirectory = strings.TrimSpace(outputDirectory)
	if outputDirectory == "" {
		return nil, &InputError{Message: "output directory is required"}
	}
	normalizedSources, err := normalizeSources(sources)
	if err != nil {
		return nil, err
	}
	newsletters, err := selectNewsletters(config.Newsletters, newsletterID)
	if err != nil {
		return nil, err
	}

	outputs := make([]string, 0, len(newsletters))
	for _, newsletter := range newsletters {
		selected, err := selectSources(newsletter, normalizedSources)
		if err != nil {
			return nil, err
		}
		documents, err := loadAndMerge(selected, week)
		if err != nil {
			return nil, fmt.Errorf("newsletter %s: %w", newsletter.ID, err)
		}
		content, err := Render(newsletter, week, documents)
		if err != nil {
			return nil, fmt.Errorf("newsletter %s: %w", newsletter.ID, err)
		}
		path := filepath.Join(outputDirectory, newsletter.ID, week+".md")
		if err := writeFile(path, []byte(content)); err != nil {
			return nil, err
		}
		outputs = append(outputs, path)
	}
	return outputs, nil
}

func selectNewsletters(newsletters []Newsletter, id string) ([]Newsletter, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		result := append([]Newsletter(nil), newsletters...)
		sort.Slice(result, func(left, right int) bool {
			return result[left].ID < result[right].ID
		})
		return result, nil
	}
	for _, newsletter := range newsletters {
		if newsletter.ID == id {
			return []Newsletter{newsletter}, nil
		}
	}
	return nil, &InputError{Message: fmt.Sprintf("newsletter %q is not configured", id)}
}

func normalizeSources(sources []Source) ([]Source, error) {
	if len(sources) == 0 {
		return nil, errors.New("at least one --source is required")
	}
	normalized := append([]Source(nil), sources...)
	seen := make(map[string]struct{}, len(normalized))
	for index := range normalized {
		source := &normalized[index]
		source.Branch = strings.TrimSpace(source.Branch)
		rawDirectory := strings.TrimSpace(source.Directory)
		source.Directory = filepath.Clean(rawDirectory)
		if !strings.HasPrefix(source.Branch, "rss/") ||
			strings.TrimSpace(strings.TrimPrefix(source.Branch, "rss/")) == "" ||
			strings.ContainsAny(source.Branch, " \t\r\n") {
			return nil, fmt.Errorf("source branch %q must use rss/<feed-id>", source.Branch)
		}
		if rawDirectory == "" {
			return nil, fmt.Errorf("source directory is required for %s", source.Branch)
		}
		if _, duplicate := seen[source.Branch]; duplicate {
			return nil, fmt.Errorf("source branch %s was provided more than once", source.Branch)
		}
		seen[source.Branch] = struct{}{}
		info, err := os.Lstat(source.Directory)
		if err != nil {
			return nil, fmt.Errorf("inspect source directory for %s: %w", source.Branch, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return nil, fmt.Errorf(
				"source directory %s for %s must be a directory",
				source.Directory,
				source.Branch,
			)
		}
	}
	sort.Slice(normalized, func(left, right int) bool {
		return normalized[left].Branch < normalized[right].Branch
	})
	return normalized, nil
}

func selectSources(newsletter Newsletter, sources []Source) ([]Source, error) {
	if len(newsletter.Sources) == 1 && newsletter.Sources[0] == "*" {
		return sources, nil
	}
	available := make(map[string]Source, len(sources))
	for _, source := range sources {
		available[source.Branch] = source
	}
	selected := make([]Source, 0, len(newsletter.Sources))
	for _, branch := range newsletter.Sources {
		source, found := available[branch]
		if !found {
			return nil, fmt.Errorf(
				"newsletter %s requires source %s, but it was not provided",
				newsletter.ID,
				branch,
			)
		}
		selected = append(selected, source)
	}
	sort.Slice(selected, func(left, right int) bool {
		return selected[left].Branch < selected[right].Branch
	})
	return selected, nil
}

func loadAndMerge(sources []Source, week string) ([]weeklyrss.UpdateDocument, error) {
	byURL := make(map[string]weeklyrss.UpdateDocument)
	for _, source := range sources {
		documents, err := weeklyrss.LoadUpdateDocuments(
			filepath.Join(source.Directory, "content"),
			week,
			source.Branch,
		)
		if err != nil {
			return nil, fmt.Errorf("load %s: %w", source.Branch, err)
		}
		for _, document := range documents {
			existing, found := byURL[document.SourceURL]
			if !found {
				byURL[document.SourceURL] = document
				continue
			}
			existing.Tags = mergeTags(existing.Tags, document.Tags)
			byURL[document.SourceURL] = existing
		}
	}
	documents := make([]weeklyrss.UpdateDocument, 0, len(byURL))
	for _, document := range byURL {
		documents = append(documents, document)
	}
	sort.Slice(documents, func(left, right int) bool {
		return lessDocument(documents[left], documents[right])
	})
	return documents, nil
}

func lessDocument(left, right weeklyrss.UpdateDocument) bool {
	switch {
	case left.Tags[0] != right.Tags[0]:
		return left.Tags[0] < right.Tags[0]
	case left.Date != right.Date:
		return left.Date < right.Date
	case left.Title != right.Title:
		return left.Title < right.Title
	default:
		return left.SourceURL < right.SourceURL
	}
}

func sortDocuments(documents []weeklyrss.UpdateDocument) ([]weeklyrss.UpdateDocument, error) {
	sorted := append([]weeklyrss.UpdateDocument(nil), documents...)
	for _, document := range sorted {
		if len(document.Tags) == 0 {
			return nil, fmt.Errorf("update %q has no area tag", document.Title)
		}
	}
	sort.Slice(sorted, func(left, right int) bool {
		return lessDocument(sorted[left], sorted[right])
	})
	return sorted, nil
}

func mergeTags(current, additional []string) []string {
	merged := make([]string, 0, len(current)+len(additional))
	seen := make(map[string]struct{}, len(current)+len(additional))
	for _, tags := range [][]string{current, additional} {
		for _, tag := range tags {
			if _, duplicate := seen[tag]; duplicate {
				continue
			}
			seen[tag] = struct{}{}
			merged = append(merged, tag)
		}
	}
	return merged
}

func Render(
	newsletter Newsletter,
	week string,
	documents []weeklyrss.UpdateDocument,
) (string, error) {
	if _, _, err := weeklyrss.ParseWeek(week); err != nil {
		return "", err
	}
	documents, err := sortDocuments(documents)
	if err != nil {
		return "", err
	}
	var builder strings.Builder
	_, _ = fmt.Fprintf(&builder, "# %s\n\n", markdownText(newsletter.Title))
	_, _ = fmt.Fprintf(&builder, "ISO week: `%s`\n", week)
	if len(documents) == 0 {
		builder.WriteString("\n_No updates were published for this newsletter during this week._\n")
		return builder.String(), nil
	}

	lastArea := ""
	for _, document := range documents {
		area := document.Tags[0]
		if area != lastArea {
			_, _ = fmt.Fprintf(&builder, "\n## %s\n", markdownText(area))
			lastArea = area
		}
		link, err := markdownURL(document.SourceURL)
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(
			&builder,
			"\n### [%s](%s)\n\n",
			markdownText(document.Title),
			link,
		)
		_, _ = fmt.Fprintf(
			&builder,
			"- Status: `%s`\n",
			strings.ReplaceAll(document.Status, "`", "\\`"),
		)
		_, _ = fmt.Fprintln(&builder, "- Tags: "+formatTags(document.Tags))
		_, _ = fmt.Fprintf(&builder, "- Summary: %s\n", markdownText(document.Summary))
		comment := "_(none)_"
		if document.Comment != "" {
			comment = markdownText(document.Comment)
		}
		_, _ = fmt.Fprintf(&builder, "- Comment: %s\n", comment)
	}
	return builder.String(), nil
}

func formatTags(tags []string) string {
	values := make([]string, 0, len(tags))
	for _, tag := range tags {
		values = append(values, "`"+strings.ReplaceAll(tag, "`", "\\`")+"`")
	}
	return strings.Join(values, ", ")
}

func writeFile(path string, data []byte) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create newsletter directory %s: %w", parent, err)
	}
	temporary, err := os.CreateTemp(parent, ".newsletter-*")
	if err != nil {
		return fmt.Errorf("create temporary newsletter %s: %w", path, err)
	}
	temporaryName := temporary.Name()
	removeTemporary := true
	defer func() {
		_ = temporary.Close()
		if removeTemporary {
			_ = os.Remove(temporaryName)
		}
	}()
	if err := temporary.Chmod(0o644); err != nil {
		return fmt.Errorf("set newsletter permissions %s: %w", path, err)
	}
	if _, err := temporary.Write(data); err != nil {
		return fmt.Errorf("write newsletter %s: %w", path, err)
	}
	if err := temporary.Sync(); err != nil {
		return fmt.Errorf("sync newsletter %s: %w", path, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close newsletter %s: %w", path, err)
	}
	if err := os.Rename(temporaryName, path); err != nil {
		return fmt.Errorf("replace newsletter %s: %w", path, err)
	}
	removeTemporary = false
	return nil
}

func markdownText(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`<`, `\<`,
		`>`, `\>`,
		`[`, `\[`,
		`]`, `\]`,
		`*`, `\*`,
		`_`, `\_`,
		"`", "\\`",
	)
	return replacer.Replace(value)
}

func markdownURL(value string) (string, error) {
	parsed, err := url.Parse(value)
	if err != nil ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" {
		return "", &InputError{
			Message: fmt.Sprintf("announcement URL must use HTTP or HTTPS: %s", value),
		}
	}
	var builder strings.Builder
	for _, r := range value {
		if r < utf8.RuneSelf && isURLSafe(byte(r)) {
			builder.WriteRune(r)
			continue
		}
		for _, b := range []byte(string(r)) {
			_, _ = fmt.Fprintf(&builder, "%%%02X", b)
		}
	}
	return builder.String(), nil
}

func isURLSafe(value byte) bool {
	const safe = ":/?#[]@!$&'*+,;=%"
	return value >= 'a' && value <= 'z' ||
		value >= 'A' && value <= 'Z' ||
		value >= '0' && value <= '9' ||
		strings.ContainsRune("-._~", rune(value)) ||
		strings.ContainsRune(safe, rune(value))
}
