package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

type slugFlags map[string]string

func (values slugFlags) String() string {
	return "service-fqn=slug"
}

func (values slugFlags) Set(value string) error {
	service, slug, ok := strings.Cut(value, "=")
	if !ok || strings.TrimSpace(service) == "" || strings.Trim(slug, "/ ") == "" {
		return fmt.Errorf("expected service-fqn=slug")
	}
	values[strings.TrimSpace(service)] = strings.Trim(slug, "/ ")
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "vesapi-openapi:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	opts := defaultExtractOptions()
	flags := flag.NewFlagSet("vesapi-openapi", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	outputPath := flags.String("o", "", "write JSON to this file instead of stdout")
	flags.StringVar(&opts.APIPrefix, "api-prefix", opts.APIPrefix, "external API gateway prefix")
	flags.Var(slugFlags(opts.ServiceSlugs), "slug", "override or add an API service slug (service-fqn=slug; repeatable)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		return fmt.Errorf("usage: vesapi-openapi [flags] FILE.vesapi.go [FILE.vesapi.go ...]")
	}

	result, err := extractFiles(flags.Args(), opts)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("encode result: %w", err)
	}
	encoded = append(encoded, '\n')
	if *outputPath != "" {
		if err := os.WriteFile(*outputPath, encoded, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", *outputPath, err)
		}
		return nil
	}
	_, err = stdout.Write(encoded)
	return err
}
