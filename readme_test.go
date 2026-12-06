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
	"strconv"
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
			if err := syntaxErr(m[1], line); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(dir, "prog")
			run := func(timeout time.Duration, what string, cmd func(context.Context) *exec.Cmd) {
				ctx, cancel := context.WithTimeout(context.Background(), timeout)
				defer cancel()
				out, err := cmd(ctx).CombinedOutput()
				if ctx.Err() == context.DeadlineExceeded {
					t.Fatalf("README.md:%d %s excedeu o timeout de %s e foi cancelado:\n%s", line, what, timeout, mapLines(string(out), line))
				}
				if err != nil {
					t.Fatalf("README.md:%d %s falhou: %v\n%s", line, what, err, mapLines(string(out), line))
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

var mainGoRe = regexp.MustCompile(`main\.go:(\d+)`)

// mapLines troca "main.go:N" por "README.md:<cerca+N>": a linha N do bloco é a
// linha cerca+N do README, pois o código começa logo após a cerca ```go.
func mapLines(s string, fence int) string {
	return mainGoRe.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.Atoi(mainGoRe.FindStringSubmatch(m)[1])
		return "README.md:" + strconv.Itoa(fence+n)
	})
}

func syntaxErr(src string, fence int) error {
	if _, err := parser.ParseFile(token.NewFileSet(), "main.go", src, parser.AllErrors); err != nil {
		return fmt.Errorf("erro de sintaxe: %s", mapLines(err.Error(), fence))
	}
	return nil
}

func TestLinhaExataDoErro(t *testing.T) {
	// cerca na linha 10; o erro está na 3ª linha do bloco => README.md:13
	err := syntaxErr("package main\n\nfunc x( {\n", 10)
	if err == nil || !strings.Contains(err.Error(), "README.md:13:") {
		t.Fatalf("esperava README.md:13, veio: %v", err)
	}
	if got := mapLines("./main.go:7:2: undefined: x", 20); !strings.HasPrefix(got, "./README.md:27:2:") {
		t.Fatalf("mapLines: %q", got)
	}
}
