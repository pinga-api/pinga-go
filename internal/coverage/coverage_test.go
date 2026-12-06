package coverage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const contractJSON = `{
  "openapi": "3.1.0",
  "paths": {
    "/v1/emails": {
      "post": {"operationId": "sendEmail", "tags": ["Envio"], "parameters": [{"name": "Idempotency-Key", "in": "header"}]}
    },
    "/v1/suppressions": {
      "get": {"operationId": "listSuppressions", "tags": ["Supressões"]},
      "post": {"operationId": "createSuppression", "tags": ["Supressões"]}
    },
    "/v1/campaigns": {
      "get": {"operationId": "listCampaigns", "tags": ["Campanhas"]}
    }
  }
}`

func contract(t *testing.T) map[string]ContractOperation {
	t.Helper()
	c, err := ReadContract([]byte(contractJSON))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func fullRegistry() map[string]RegistryEntry {
	return map[string]RegistryEntry{
		"sendEmail":         {"POST", "/v1/emails", true},
		"listSuppressions":  {"GET", "/v1/suppressions", false},
		"createSuppression": {"POST", "/v1/suppressions", false},
	}
}

func used(ids ...string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}

func config(tags ...string) Config {
	var c Config
	c.Scope.Tags = tags
	return c
}

func exclude(c Config, id, reason string) Config {
	c.Exclusions = append(c.Exclusions, struct {
		OperationID string `json:"operationId"`
		Reason      string `json:"reason"`
	}{id, reason})
	return c
}

func hasFailure(r Report, sub string) bool {
	for _, f := range r.Failures {
		if strings.Contains(f, sub) {
			return true
		}
	}
	return false
}

var allUsed = used("sendEmail", "listSuppressions", "createSuppression")

func TestReadContract(t *testing.T) {
	c := contract(t)
	if len(c) != 4 || !c["sendEmail"].Idempotent || c["listSuppressions"].Idempotent || c["listCampaigns"].Tag != "Campanhas" {
		t.Errorf("contrato = %+v", c)
	}
	if _, err := ReadContract([]byte(`[]`)); err == nil {
		t.Error("devia recusar JSON que não é OpenAPI")
	}
}

func TestPassesWithScopeCovered(t *testing.T) {
	r := Check(contract(t), fullRegistry(), allUsed, config("Envio", "Supressões"))
	if len(r.Failures) != 0 || r.InScope != 3 || r.Covered != 3 {
		t.Errorf("report = %+v", r)
	}
}

func TestFailsOnUncoveredScopeOperation(t *testing.T) {
	reg := fullRegistry()
	delete(reg, "createSuppression")
	r := Check(contract(t), reg, used("sendEmail", "listSuppressions"), config("Envio", "Supressões"))
	if !hasFailure(r, "createSuppression (POST /v1/suppressions, Supressões): operação do escopo sem método") {
		t.Errorf("falhas = %v", r.Failures)
	}
}

func TestExclusions(t *testing.T) {
	reg := fullRegistry()
	delete(reg, "createSuppression")
	u := used("sendEmail", "listSuppressions")
	r := Check(contract(t), reg, u, exclude(config("Envio", "Supressões"), "createSuppression", "fica para a v2"))
	if len(r.Failures) != 0 || r.Excluded != 1 {
		t.Errorf("exclusão justificada: %v", r.Failures)
	}
	r = Check(contract(t), reg, u, exclude(config("Envio", "Supressões"), "createSuppression", " "))
	if !hasFailure(r, "exclusão sem motivo") {
		t.Errorf("sem motivo: %v", r.Failures)
	}
	r = Check(contract(t), fullRegistry(), allUsed, exclude(config("Envio", "Supressões"), "createSuppression", "x"))
	if !hasFailure(r, "excluída, mas o SDK já a cobre") {
		t.Errorf("vencida: %v", r.Failures)
	}
	r = Check(contract(t), fullRegistry(), allUsed, exclude(config("Envio", "Supressões"), "sumiu", "x"))
	if !hasFailure(r, "não existe mais no contrato") {
		t.Errorf("inexistente: %v", r.Failures)
	}
	r = Check(contract(t), fullRegistry(), allUsed, exclude(config("Envio", "Supressões"), "listCampaigns", "x"))
	if !hasFailure(r, "fora do escopo") {
		t.Errorf("fora do escopo: %v", r.Failures)
	}
}

func TestFailsOnOperationRemovedFromContract(t *testing.T) {
	reg := fullRegistry()
	reg["oldOp"] = RegistryEntry{"GET", "/v1/old", false}
	u := used("sendEmail", "listSuppressions", "createSuppression", "oldOp")
	r := Check(contract(t), reg, u, config("Envio"))
	if !hasFailure(r, "oldOp: o SDK tem método para uma operação que não existe mais") {
		t.Errorf("falhas = %v", r.Failures)
	}
}

func TestFailsOnMethodPathOrIdempotencyDrift(t *testing.T) {
	reg := fullRegistry()
	reg["listSuppressions"] = RegistryEntry{"GET", "/v1/suppression", false}
	reg["sendEmail"] = RegistryEntry{"POST", "/v1/emails", false}
	reg["createSuppression"] = RegistryEntry{"PUT", "/v1/suppressions", true}
	r := Check(contract(t), reg, allUsed, config("Envio", "Supressões"))
	for _, want := range []string{
		"listSuppressions: o SDK chama GET /v1/suppression, o contrato diz GET /v1/suppressions",
		"sendEmail: o SDK não manda Idempotency-Key, o contrato declara o header",
		"createSuppression: o SDK chama PUT",
		"createSuppression: o SDK manda Idempotency-Key, o contrato não declara o header",
	} {
		if !hasFailure(r, want) {
			t.Errorf("faltou %q em %v", want, r.Failures)
		}
	}
}

func TestFailsOnUnusedEntryUnknownCallAndMissingTag(t *testing.T) {
	r := Check(contract(t), fullRegistry(), used("sendEmail", "listSuppressions", "ghost"), config("Envio", "Supressões", "Inexistente"))
	for _, want := range []string{
		"createSuppression: está no registro, mas nenhum método do SDK a chama",
		"ghost: um método chama uma operação que não está no registro",
		`Tag de escopo "Inexistente" não existe no contrato`,
	} {
		if !hasFailure(r, want) {
			t.Errorf("faltou %q em %v", want, r.Failures)
		}
	}
}

func TestOutOfScopeCovered(t *testing.T) {
	reg := fullRegistry()
	reg["listCampaigns"] = RegistryEntry{"GET", "/v1/campaigns", false}
	u := used("sendEmail", "listSuppressions", "createSuppression", "listCampaigns")
	r := Check(contract(t), reg, u, config("Envio", "Supressões"))
	if len(r.Failures) != 0 || len(r.OutOfScopeCovered) != 1 || r.OutOfScopeCovered[0] != "listCampaigns" {
		t.Errorf("report = %+v", r)
	}
}

func TestFindUsedOperations(t *testing.T) {
	src := `
	if err := s.c.request(ctx, "sendEmail", call{body: params}, out, opts); err != nil {
	return paginate[NotificationType](ctx, s.c, "listNotificationTypes", call{}, opts)
	return paginate[Page[X]](ctx, s.c,
		"listX", call{}, opts)
	// requestSomething(ctx, "naoConta")
	`
	got := FindUsedOperations([]string{src})
	for _, id := range []string{"sendEmail", "listNotificationTypes", "listX"} {
		if !got[id] {
			t.Errorf("não achou %s em %v", id, got)
		}
	}
	if got["naoConta"] || len(got) != 3 {
		t.Errorf("achou demais: %v", got)
	}
}

// O SDK de verdade contra o contrato vendorizado: o mesmo que `go run ./cmd/check-coverage`.
func TestSDKIsGreenAgainstVendoredContract(t *testing.T) {
	root := filepath.Join("..", "..")
	doc, err := os.ReadFile(filepath.Join(root, "openapi", "openapi-public.json"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadContract(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(c) == 0 {
		t.Fatal("contrato vazio")
	}
	// O registro vem do pacote raiz; aqui só conferimos que a CLI acharia as chamadas.
	files, _ := filepath.Glob(filepath.Join(root, "*.go"))
	var sources []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		sources = append(sources, string(b))
	}
	if n := len(FindUsedOperations(sources)); n != 42 {
		t.Errorf("métodos do SDK chamam %d operações, esperava 42", n)
	}
}
