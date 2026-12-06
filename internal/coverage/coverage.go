// Package coverage tem a lógica do gate de cobertura SDK × contrato, separada da CLI
// (cmd/check-coverage) para poder ser testada.
//
// O desenho é o mesmo dos SDKs das outras linguagens:
//  1. o SDK declara, num registro (pinga.Operations), cada operationId que cobre, com método,
//     path e se manda Idempotency-Key;
//  2. o gate lê o contrato publicado (openapi-public.json) e um arquivo de escopo
//     (sdk-coverage.json: tags obrigatórias + exclusões justificadas);
//  3. falha quando uma operação do escopo não tem método, quando um método aponta para uma
//     operação que não existe mais (ou mudou de método, path ou idempotência), quando uma
//     entrada do registro não é usada por nenhum método, e quando uma exclusão está vencida.
package coverage

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// ContractOperation é uma operação lida do contrato.
type ContractOperation struct {
	OperationID string
	Method      string
	Path        string
	Tag         string
	Idempotent  bool
}

// RegistryEntry é uma entrada do registro do SDK.
type RegistryEntry struct {
	Method     string
	Path       string
	Idempotent bool
}

// Config é o sdk-coverage.json.
type Config struct {
	Scope struct {
		Tags []string `json:"tags"`
	} `json:"scope"`
	Exclusions []struct {
		OperationID string `json:"operationId"`
		Reason      string `json:"reason"`
	} `json:"exclusions"`
}

// Report é o resultado do gate.
type Report struct {
	Failures          []string
	InScope           int
	Covered           int
	Excluded          int
	OutOfScopeCovered []string
}

var methods = []string{"get", "post", "put", "patch", "delete"}

type openAPIOperation struct {
	OperationID string   `json:"operationId"`
	Tags        []string `json:"tags"`
	Parameters  []struct {
		Name string `json:"name"`
		In   string `json:"in"`
	} `json:"parameters"`
}

// ReadContract lê as operações de um documento OpenAPI.
func ReadContract(document []byte) (map[string]ContractOperation, error) {
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(document, &doc); err != nil {
		return nil, fmt.Errorf("contrato não é JSON: %w", err)
	}
	if doc.Paths == nil {
		return nil, fmt.Errorf("contrato sem `paths`")
	}
	ops := map[string]ContractOperation{}
	for path, item := range doc.Paths {
		for _, m := range methods {
			raw, ok := item[m]
			if !ok {
				continue
			}
			var op openAPIOperation
			if err := json.Unmarshal(raw, &op); err != nil || op.OperationID == "" {
				continue
			}
			c := ContractOperation{OperationID: op.OperationID, Method: strings.ToUpper(m), Path: path}
			if len(op.Tags) > 0 {
				c.Tag = op.Tags[0]
			}
			for _, p := range op.Parameters {
				if p.In == "header" && strings.EqualFold(p.Name, "idempotency-key") {
					c.Idempotent = true
				}
			}
			ops[op.OperationID] = c
		}
	}
	return ops, nil
}

// Check roda as regras do gate.
func Check(contract map[string]ContractOperation, registry map[string]RegistryEntry, used map[string]bool, cfg Config) Report {
	var r Report
	fail := func(format string, a ...any) { r.Failures = append(r.Failures, fmt.Sprintf(format, a...)) }

	scope := map[string]bool{}
	for _, t := range cfg.Scope.Tags {
		scope[t] = true
	}
	excluded := map[string]string{}
	for _, e := range cfg.Exclusions {
		excluded[e.OperationID] = e.Reason
	}

	for _, tag := range cfg.Scope.Tags {
		found := false
		for _, op := range contract {
			if op.Tag == tag {
				found = true
				break
			}
		}
		if !found {
			fail("Tag de escopo %q não existe no contrato.", tag)
		}
	}

	for _, id := range sortedKeys(registry) {
		entry := registry[id]
		op, ok := contract[id]
		if !ok {
			fail("%s: o SDK tem método para uma operação que não existe mais no contrato.", id)
			continue
		}
		if op.Method != entry.Method || op.Path != entry.Path {
			fail("%s: o SDK chama %s %s, o contrato diz %s %s.", id, entry.Method, entry.Path, op.Method, op.Path)
		}
		if op.Idempotent != entry.Idempotent {
			fail("%s: o SDK %s Idempotency-Key, o contrato %s o header.", id,
				pick(entry.Idempotent, "manda", "não manda"), pick(op.Idempotent, "declara", "não declara"))
		}
		if !used[id] {
			fail("%s: está no registro, mas nenhum método do SDK a chama.", id)
		}
	}

	for _, id := range sortedKeys(used) {
		if _, ok := registry[id]; !ok {
			fail("%s: um método chama uma operação que não está no registro.", id)
		}
	}

	for _, id := range sortedKeys(excluded) {
		if strings.TrimSpace(excluded[id]) == "" {
			fail("%s: exclusão sem motivo.", id)
		}
		if op, ok := contract[id]; !ok {
			fail("%s: exclusão de uma operação que não existe mais no contrato. Remova a entrada.", id)
		} else if !scope[op.Tag] {
			fail("%s: exclusão de uma operação fora do escopo. Remova a entrada.", id)
		}
		if _, ok := registry[id]; ok {
			fail("%s: excluída, mas o SDK já a cobre. Remova a exclusão.", id)
		}
	}

	for _, id := range sortedKeys(contract) {
		op := contract[id]
		if !scope[op.Tag] {
			continue
		}
		r.InScope++
		if _, ok := registry[id]; ok {
			r.Covered++
		} else if _, ok := excluded[id]; !ok {
			fail("%s (%s %s, %s): operação do escopo sem método no SDK.", id, op.Method, op.Path, op.Tag)
		}
	}
	r.Excluded = len(excluded)

	for _, id := range sortedKeys(registry) {
		if op, ok := contract[id]; ok && op.Tag != "" && !scope[op.Tag] {
			r.OutOfScopeCovered = append(r.OutOfScopeCovered, id)
		}
	}
	return r
}

var usedPattern = regexp.MustCompile(`\b(?:request|paginate)(?:\[[^(]*\])?\(\s*ctx,\s*(?:s\.c,\s*)?"(\w+)"`)

// FindUsedOperations devolve os operationIds que os métodos de recurso passam a
// `request(ctx, "...")` ou `paginate[T](ctx, s.c, "...")`.
func FindUsedOperations(sources []string) map[string]bool {
	used := map[string]bool{}
	for _, src := range sources {
		for _, m := range usedPattern.FindAllStringSubmatch(src, -1) {
			used[m[1]] = true
		}
	}
	return used
}

func pick(b bool, yes, no string) string {
	if b {
		return yes
	}
	return no
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
