// Atualiza a cópia vendorizada do contrato público (openapi/openapi-public.json).
//
//	go run ./cmd/sync-contract            # de https://docs.pinga.api.br/openapi-public.json
//	go run ./cmd/sync-contract <fonte>    # caminho local ou outra URL
//
// Grava o texto como veio, sem reformatar: a cópia fica idêntica byte a byte ao artefato publicado.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	source := "https://docs.pinga.api.br/openapi-public.json"
	if len(os.Args) > 1 {
		source = os.Args[1]
	}
	if err := run(source); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(source string) error {
	var text []byte
	var err error
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		client := &http.Client{Timeout: 30 * time.Second}
		resp, gerr := client.Get(source)
		if gerr != nil {
			return gerr
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s respondeu %d", source, resp.StatusCode)
		}
		text, err = io.ReadAll(resp.Body)
	} else {
		text, err = os.ReadFile(source)
	}
	if err != nil {
		return err
	}
	var doc struct {
		OpenAPI string          `json:"openapi"`
		Paths   json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(text, &doc); err != nil {
		return fmt.Errorf("%s não devolveu JSON: %w", source, err)
	}
	if doc.OpenAPI == "" || len(doc.Paths) == 0 {
		return fmt.Errorf("%s não parece um documento OpenAPI", source)
	}
	if err := os.WriteFile("openapi/openapi-public.json", text, 0o644); err != nil {
		return err
	}
	fmt.Printf("openapi/openapi-public.json atualizado a partir de %s\n", source)
	return nil
}
