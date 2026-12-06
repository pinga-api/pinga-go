// Gate de cobertura SDK × contrato. Ver internal/coverage para as regras.
//
//	go run ./cmd/check-coverage                        # contra openapi/openapi-public.json
//	go run ./cmd/check-coverage -contract <caminho|url>
//
// Roda a partir da raiz do repositório.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	pinga "github.com/pinga-api/pinga-go"
	"github.com/pinga-api/pinga-go/internal/coverage"
)

func main() {
	source := flag.String("contract", "openapi/openapi-public.json", "caminho ou URL do openapi-public.json")
	flag.Parse()
	if err := run(*source); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(source string) error {
	doc, err := load(source)
	if err != nil {
		return err
	}
	contract, err := coverage.ReadContract(doc)
	if err != nil {
		return err
	}
	cfgBytes, err := os.ReadFile("sdk-coverage.json")
	if err != nil {
		return err
	}
	var cfg coverage.Config
	if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
		return fmt.Errorf("sdk-coverage.json: %w", err)
	}

	registry := map[string]coverage.RegistryEntry{}
	for id, op := range pinga.Operations {
		registry[id] = coverage.RegistryEntry{Method: op.Method, Path: op.Path, Idempotent: op.Idempotent}
	}

	files, err := filepath.Glob("*.go")
	if err != nil {
		return err
	}
	var sources []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		sources = append(sources, string(b))
	}

	r := coverage.Check(contract, registry, coverage.FindUsedOperations(sources), cfg)
	fmt.Printf("Contrato: %s\n", source)
	fmt.Printf("Escopo (%s): %d/%d operações cobertas, %d excluídas.\n", strings.Join(cfg.Scope.Tags, ", "), r.Covered, r.InScope, r.Excluded)
	if len(r.OutOfScopeCovered) > 0 {
		fmt.Printf("Fora do escopo, também cobertas: %s\n", strings.Join(r.OutOfScopeCovered, ", "))
	}
	if len(r.Failures) > 0 {
		fmt.Fprintf(os.Stderr, "\n%d falha(s):\n", len(r.Failures))
		for _, f := range r.Failures {
			fmt.Fprintf(os.Stderr, "  - %s\n", f)
		}
		return fmt.Errorf("gate de cobertura vermelho")
	}
	fmt.Println("Gate de cobertura verde.")
	return nil
}

func load(source string) ([]byte, error) {
	if !strings.HasPrefix(source, "http://") && !strings.HasPrefix(source, "https://") {
		return os.ReadFile(source)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(source)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s respondeu %d", source, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}
