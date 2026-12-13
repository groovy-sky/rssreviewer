package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/groovy-sky/reviewer/internal/newsletter"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("generate-newsletter", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "configs/newsletters.json", "newsletter configuration")
	week := flags.String("week", "", "ISO week in YYYY-Www format")
	outputDirectory := flags.String("output-dir", "", "newsletter publication root")
	newsletterID := flags.String("newsletter", "", "configured newsletter ID; defaults to all")
	var sources sourceFlags
	flags.Var(&sources, "source", "RSS source in branch=directory form; repeat for every feed")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: generate-newsletter [flags]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 || *week == "" || *outputDirectory == "" || len(sources) == 0 {
		_, _ = fmt.Fprintln(
			stderr,
			"error: --config, --week, --output-dir, and at least one --source are required",
		)
		flags.Usage()
		return 2
	}
	config, err := newsletter.LoadConfig(*configPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	outputs, err := newsletter.Generate(
		config,
		*week,
		*outputDirectory,
		*newsletterID,
		sources,
	)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	for _, output := range outputs {
		_, _ = fmt.Fprintf(stdout, "wrote %s\n", output)
	}
	return 0
}

type sourceFlags []newsletter.Source

func (sources *sourceFlags) String() string {
	values := make([]string, 0, len(*sources))
	for _, source := range *sources {
		values = append(values, source.Branch+"="+source.Directory)
	}
	return strings.Join(values, ",")
}

func (sources *sourceFlags) Set(value string) error {
	branch, directory, found := strings.Cut(value, "=")
	branch = strings.TrimSpace(branch)
	directory = strings.TrimSpace(directory)
	if !found || branch == "" || directory == "" {
		return errors.New("--source must use branch=directory")
	}
	*sources = append(*sources, newsletter.Source{
		Branch:    branch,
		Directory: directory,
	})
	return nil
}
