package pinga

import (
	"bytes"
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// O tipo secret, formatado sozinho (sem passar pelo Client.Format), nunca pode revelar a chave.
func TestSecretNuncaRevelaAChave(t *testing.T) {
	const chave = "pk_test_SEGREDO_nao_pode_vazar"
	type contem struct{ Chave secret }

	valor := secret(chave)
	alvos := map[string]any{
		"valor":    valor,
		"ponteiro": &valor,
		"struct":   contem{Chave: valor},
		"struct*":  &contem{Chave: valor},
	}
	hex := fmt.Sprintf("%x", chave)
	for nome, alvo := range alvos {
		for _, verbo := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			saida := fmt.Sprintf(verbo, alvo)
			if strings.Contains(saida, chave) || strings.Contains(saida, hex) {
				t.Errorf("%s com %s vazou a chave", nome, verbo)
			}
		}
	}
	if got := fmt.Sprintf("%v", valor); got != "[REDACTED]" {
		t.Errorf("%%v = %q, quer [REDACTED]", got)
	}
}

const chaveBorda = "pk_test_SEGREDO_borda"

func semChave(t *testing.T, contexto, saida string) {
	t.Helper()
	if strings.Contains(saida, chaveBorda) || strings.Contains(saida, fmt.Sprintf("%x", chaveBorda)) {
		t.Errorf("%s vazou a chave: %q", contexto, saida)
	}
}

// Cada método é fixado por um teste que falha se só ele for removido.
func TestSecretMetodosIsolados(t *testing.T) {
	// Asserções de interface: remover um método dá falha de teste, não de compilação.
	var s any = secret(chaveBorda)
	if v, ok := s.(fmt.Stringer); !ok || v.String() != "[REDACTED]" {
		t.Errorf("String ausente ou errado: %v", ok)
	}
	if v, ok := s.(fmt.GoStringer); !ok || v.GoString() != `"[REDACTED]"` {
		t.Errorf("GoString ausente ou errado: %v", ok)
	}
	if v, ok := s.(encoding.TextMarshaler); !ok {
		t.Error("MarshalText ausente")
	} else if b, err := v.MarshalText(); err != nil || string(b) != "[REDACTED]" {
		t.Errorf("MarshalText() = %q, %v", b, err)
	}
	j, err := json.Marshal(s)
	if err != nil || string(j) != `"[REDACTED]"` {
		t.Errorf("json.Marshal = %s, %v", j, err)
	}
	v, ok := s.(fmt.Formatter)
	if !ok {
		t.Fatal("Format ausente")
	}
	var buf bytes.Buffer
	v.Format(fmtState{&buf}, 'v')
	if buf.String() != "[REDACTED]" {
		t.Errorf("Format direto = %q", buf.String())
	}
}

// fmtState permite chamar Format diretamente, sem passar pelo fmt.
type fmtState struct{ *bytes.Buffer }

func (fmtState) Width() (int, bool)     { return 0, false }
func (fmtState) Precision() (int, bool) { return 0, false }
func (fmtState) Flag(int) bool          { return false }

func TestSecretCasosDeBorda(t *testing.T) {
	type contem struct {
		Chave secret  `json:"chave"`
		Ptr   *secret `json:"ptr"`
	}
	s := secret(chaveBorda)
	var nulo *secret
	var iface any
	casos := map[string]any{
		"nil":           iface,
		"ponteiro nil":  nulo,
		"slice":         []secret{s, s},
		"slice ptr":     []*secret{&s, nil},
		"map valor":     map[string]secret{"k": s},
		"map chave":     map[secret]int{s: 1},
		"struct":        contem{Chave: s, Ptr: &s},
		"embrulhado":    fmt.Errorf("falhou com %v: %w", s, errors.New("x")),
		"embrulhado %w": fmt.Errorf("falhou: %w", fmt.Errorf("%+v", contem{Chave: s})),
	}
	for nome, alvo := range casos {
		for _, verbo := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
			semChave(t, nome+" "+verbo, fmt.Sprintf(verbo, alvo))
		}
		// encoding/json usa a string crua de chave de map com Kind string, ignorando MarshalText
		// (limitação da stdlib; secret não é usado como chave). Só fmt é verificado nesse caso.
		if _, ok := alvo.(error); ok || nome == "map chave" {
			continue
		}
		if j, err := json.Marshal(alvo); err == nil {
			semChave(t, nome+" json", string(j))
		}
	}
	j, err := json.Marshal(contem{Chave: s, Ptr: &s})
	if err != nil || string(j) != `{"chave":"[REDACTED]","ptr":"[REDACTED]"}` {
		t.Errorf("json struct = %s, %v", j, err)
	}
	if got := fmt.Sprintf("%v", nulo); strings.Contains(got, chaveBorda) {
		t.Errorf("ponteiro nil vazou: %q", got)
	}
}

func TestSecretNoSlogENoErroEmbrulhado(t *testing.T) {
	s := secret(chaveBorda)
	for nome, h := range map[string]func(*bytes.Buffer) slog.Handler{
		"text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
		"json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
	} {
		var buf bytes.Buffer
		l := slog.New(h(&buf))
		l.Info("msg", "chave", s, "ptr", &s, slog.Any("lista", []secret{s}), slog.Group("g", "k", s))
		l.Error("erro", "err", fmt.Errorf("embrulho: %w", fmt.Errorf("%v", s)))
		semChave(t, "slog "+nome, buf.String())
		if !strings.Contains(buf.String(), "REDACTED") {
			t.Errorf("slog %s sem marca de redação: %s", nome, buf.String())
		}
	}
	err := fmt.Errorf("nível2: %w", fmt.Errorf("nível1: %w", errors.New(fmt.Sprint(s))))
	semChave(t, "erro embrulhado", err.Error())
}
