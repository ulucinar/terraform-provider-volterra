// Command schema-compat compares Terraform provider schema JSON documents.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
)

func main() {
	baselinePath := flag.String("baseline", "testdata/compat/schema-v0.11.49.json", "baseline Terraform schema JSON")
	candidatePath := flag.String("candidate", "", "candidate Terraform schema JSON")
	providerAddress := flag.String("provider", "registry.terraform.io/volterraedge/volterra", "provider address to compare")
	flag.Parse()

	if *candidatePath == "" {
		fmt.Fprintln(os.Stderr, "-candidate is required")
		os.Exit(2)
	}

	baseline, err := loadProviderSchema(*baselinePath, *providerAddress)
	if err != nil {
		fatal(err)
	}
	candidate, err := loadProviderSchema(*candidatePath, *providerAddress)
	if err != nil {
		fatal(err)
	}
	if !reflect.DeepEqual(baseline, candidate) {
		fmt.Fprintln(os.Stderr, "Terraform provider schemas differ")
		os.Exit(1)
	}
	fmt.Println("Terraform provider schemas are identical")
}

func loadProviderSchema(path, address string) (any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var document struct {
		ProviderSchemas map[string]json.RawMessage `json:"provider_schemas"`
	}
	if err := json.Unmarshal(b, &document); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	raw, ok := document.ProviderSchemas[address]
	if !ok {
		return nil, fmt.Errorf("provider %q is absent from %s", address, path)
	}
	var schema any
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, fmt.Errorf("decode provider %q from %s: %w", address, path, err)
	}
	return schema, nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
