package pinga_test

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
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
			root, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			// Fonte e binário ficam em t.TempDir(), fora do repositório; o módulo
			// temporário aponta para o código local via replace.
			dir := t.TempDir()
			gomod := fmt.Sprintf("module readmeprog\n\ngo 1.24\n\nrequire github.com/pinga-api/pinga-go v0.0.0\n\nreplace github.com/pinga-api/pinga-go => %s\n", root)
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o600); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(dir, "main.go")
			if err := os.WriteFile(src, []byte(m[1]), 0o600); err != nil {
				t.Fatal(err)
			}
			// o bloco começa na linha seguinte à cerca ```go
			if _, err := parser.ParseFile(token.NewFileSet(), "main.go", m[1], parser.AllErrors); err != nil {
				t.Fatalf("README.md:%d erro de sintaxe (linhas de main.go contam a partir de %d): %v", line, line+1, err)
			}
			bin := filepath.Join(dir, "prog")
			run := func(timeout time.Duration, what string, cmd func(context.Context) *exec.Cmd) {
				ctx, cancel := context.WithTimeout(context.Background(), timeout)
				defer cancel()
				out, err := cmd(ctx).CombinedOutput()
				if ctx.Err() == context.DeadlineExceeded {
					t.Fatalf("README.md:%d %s excedeu o timeout de %s e foi cancelado:\n%s", line, what, timeout, out)
				}
				if err != nil {
					t.Fatalf("README.md:%d %s falhou: %v\n%s", line, what, err, out)
				}
			}
			run(2*time.Minute, "compilação", func(ctx context.Context) *exec.Cmd {
				c := exec.CommandContext(ctx, "go", "build", "-o", bin, ".")
				c.Dir = dir
				c.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
				return c
			})
			run(30*time.Second, "execução", func(ctx context.Context) *exec.Cmd {
				c := exec.CommandContext(ctx, bin)
				c.Env = append(os.Environ(), "PINGA_API_KEY=pg_test_readmereadmereadme1234", "PINGA_BASE_URL="+srv.URL)
				return c
			})
		})
	}
	if n < 2 {
		t.Fatalf("esperava ao menos 2 programas completos no README (primeiro envio e HTML direto), achei %d", n)
	}
}
