package pinga

import (
	"fmt"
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
