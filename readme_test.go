package pinga_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var goBlockRe = regexp.MustCompile("(?s)```go\n(.*?)```")

// TestREADMEProgramas extrai os blocos Go do README que são programas completos
// (package main), compila e executa cada um contra um mock local da API.
func TestREADMEProgramas(t *testing.T) {
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"delivery_id":"d_1","status":"queued"}`)
	}))
	defer srv.Close()

	n := 0
	for i, m := range goBlockRe.FindAllStringSubmatch(string(readme), -1) {
		if !strings.HasPrefix(strings.TrimSpace(m[1]), "package main") {
			continue // trechos soltos de documentação não são programas
		}
		n++
		line := strings.Count(string(readme[:strings.Index(string(readme), m[0])]), "\n") + 1
		t.Run(fmt.Sprintf("bloco%d_linha%d", i+1, line), func(t *testing.T) {
			dir, err := os.MkdirTemp(".", ".readme-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(m[1]), 0o600); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(t.TempDir(), "prog")
			if out, err := exec.Command("go", "build", "-o", bin, "./"+dir).CombinedOutput(); err != nil {
				t.Fatalf("README.md:%d não compila:\n%s", line, out)
			}
			cmd := exec.Command(bin)
			cmd.Env = append(os.Environ(), "PINGA_API_KEY=pg_test_readmereadmereadme1234", "PINGA_BASE_URL="+srv.URL)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("README.md:%d falhou ao rodar: %v\n%s", line, err, out)
			}
		})
	}
	if n < 2 {
		t.Fatalf("esperava ao menos 2 programas completos no README (primeiro envio e HTML direto), achei %d", n)
	}
}
