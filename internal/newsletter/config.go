package newsletter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

var newsletterIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type Config struct {
	Newsletters []Newsletter `json:"newsletters"`
}

type Newsletter struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Sources []string `json:"sources"`
}

func LoadConfig(path string) (Config, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return Config{}, &InputError{Message: "newsletter config path is required"}
	}
	file, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open newsletter config %s: %w", path, err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var config Config
	if err := decoder.Decode(&config); err != nil {
		return Config{}, &InputError{
			Message: fmt.Sprintf("decode newsletter config %s: %v", path, err),
			Err:     err,
		}
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			err = errors.New("multiple JSON values")
		}
		return Config{}, &InputError{
			Message: fmt.Sprintf("decode newsletter config %s: %v", path, err),
			Err:     err,
		}
	}
	if err := validateConfig(config); err != nil {
		return Config{}, &InputError{
			Message: fmt.Sprintf("validate newsletter config %s: %v", path, err),
			Err:     err,
		}
	}
	return config, nil
}

func validateConfig(config Config) error {
	if len(config.Newsletters) == 0 {
		return errors.New("newsletters must contain at least one definition")
	}
	seenIDs := make(map[string]struct{}, len(config.Newsletters))
	for index := range config.Newsletters {
		newsletter := &config.Newsletters[index]
		newsletter.ID = strings.TrimSpace(newsletter.ID)
		newsletter.Title = strings.TrimSpace(newsletter.Title)
		if !newsletterIDPattern.MatchString(newsletter.ID) {
			return fmt.Errorf("newsletter id %q must use lowercase kebab-case", newsletter.ID)
		}
		if _, duplicate := seenIDs[newsletter.ID]; duplicate {
			return fmt.Errorf("newsletter id %q is duplicated", newsletter.ID)
		}
		seenIDs[newsletter.ID] = struct{}{}
		if newsletter.Title == "" {
			return fmt.Errorf("newsletter %s title is required", newsletter.ID)
		}
		if len(newsletter.Sources) == 0 {
			return fmt.Errorf("newsletter %s must select at least one source", newsletter.ID)
		}
		seenSources := make(map[string]struct{}, len(newsletter.Sources))
		hasWildcard := false
		for sourceIndex, source := range newsletter.Sources {
			source = strings.TrimSpace(source)
			newsletter.Sources[sourceIndex] = source
			switch {
			case source == "*":
				hasWildcard = true
			case strings.HasPrefix(source, "rss/") &&
				len(strings.TrimPrefix(source, "rss/")) > 0 &&
				!strings.ContainsAny(source, " \t\r\n"):
			default:
				return fmt.Errorf(
					"newsletter %s source %q must be * or rss/<feed-id>",
					newsletter.ID,
					source,
				)
			}
			if _, duplicate := seenSources[source]; duplicate {
				return fmt.Errorf(
					"newsletter %s source %q is duplicated",
					newsletter.ID,
					source,
				)
			}
			seenSources[source] = struct{}{}
		}
		if hasWildcard && len(newsletter.Sources) != 1 {
			return fmt.Errorf("newsletter %s cannot combine * with explicit sources", newsletter.ID)
		}
	}
	return nil
}
