// Smoke de integração: o SDK de verdade contra uma API de verdade.
//
// Parametrizado por base URL. Sem PINGA_SMOKE_BASE_URL, a suíte é pulada.
//
// Contra a stack de E2E local do monorepo (`e2e/`, API em http://localhost:8080):
//
//	PINGA_SMOKE_BASE_URL=http://localhost:8080 PINGA_SMOKE_PROVISION=1 go test ./smoke -v -count=1
//
// PINGA_SMOKE_PROVISION=1 cria um tenant isolado pela fixture `/internal/test/organizations`,
// que só existe na stack de E2E — e o smoke recusa provisionar fora de loopback. Contra qualquer
// outro ambiente, passe a chave e o remetente:
//
//	PINGA_SMOKE_BASE_URL=... PINGA_API_KEY=pg_test_... PINGA_SMOKE_FROM=no-reply@seu-dominio \
//	PINGA_SMOKE_TO=sink@seu-dominio go test ./smoke -v -count=1
//
// O smoke manda emails de verdade (um envio, um reenvio idempotente e um disparo de tipo de
// notificação). Fora da stack local, use um destinatário que você controla.
package smoke

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	pinga "github.com/pinga-api/pinga-go"
)

type tenant struct{ apiKey, from, to string }

func provision(t *testing.T, base, runID string) tenant {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	if h := u.Hostname(); h != "localhost" && h != "127.0.0.1" && h != "::1" {
		t.Fatalf("PINGA_SMOKE_PROVISION só roda contra loopback, não contra %s", h)
	}
	body, _ := json.Marshal(map[string]string{"name": "SDK Go smoke " + runID, "slug": "sdk-go-smoke-" + runID, "plan": "growth"})
	resp, err := http.Post(base+"/internal/test/organizations", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("provisionamento falhou: %d", resp.StatusCode)
	}
	var out struct {
		Org struct {
			DefaultSenderEmail string `json:"default_sender_email"`
		} `json:"org"`
		APIKey struct {
			Plaintext string `json:"plaintext"`
		} `json:"api_key"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return tenant{out.APIKey.Plaintext, out.Org.DefaultSenderEmail, "sdk-go-smoke-" + runID + "@example.com"}
}

func waitFor[T any](t *testing.T, label string, read func() (T, error), done func(T) bool) T {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		v, err := read()
		if err != nil {
			t.Fatal(err)
		}
		if done(v) {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatalf("tempo esgotado esperando %s: %+v", label, v)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func TestSmoke(t *testing.T) {
	base := strings.TrimRight(os.Getenv("PINGA_SMOKE_BASE_URL"), "/")
	if base == "" {
		t.Skip("PINGA_SMOKE_BASE_URL não definida")
	}
	runID := fmt.Sprintf("%x", time.Now().UnixNano())[6:]
	var tn tenant
	if os.Getenv("PINGA_SMOKE_PROVISION") == "1" {
		tn = provision(t, base, runID)
	} else {
		tn = tenant{os.Getenv("PINGA_API_KEY"), os.Getenv("PINGA_SMOKE_FROM"), os.Getenv("PINGA_SMOKE_TO")}
		if tn.apiKey == "" || tn.from == "" || tn.to == "" {
			t.Fatal("sem PINGA_SMOKE_PROVISION=1, defina PINGA_API_KEY, PINGA_SMOKE_FROM e PINGA_SMOKE_TO")
		}
	}
	client, err := pinga.NewClient(pinga.WithAPIKey(tn.apiKey), pinga.WithBaseURL(base))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	slug := "sdk_go_smoke_" + runID
	var templateID string

	t.Run("cria e publica um template", func(t *testing.T) {
		created, err := client.Templates.Create(ctx, &pinga.CreateTemplateParams{
			Slug: slug, Name: "SDK Go smoke " + runID, FromAddress: pinga.String(tn.from),
			Subject: pinga.String("Oi {{ nome }}"), Body: pinga.String("<p>Oi {{ nome }}, este é o smoke do SDK Go.</p>"),
		})
		if err != nil {
			t.Fatal(err)
		}
		templateID = created.ID
		if _, err := client.Templates.Update(ctx, templateID, &pinga.UpdateTemplateParams{Subject: pinga.String("Olá {{ nome }}")}); err != nil {
			t.Fatal(err)
		}
		published, err := client.Templates.Publish(ctx, templateID, &pinga.PublishTemplateParams{ChangeSummary: pinga.String("smoke")})
		if err != nil || published.ID != templateID {
			t.Fatalf("publish: %v", err)
		}
		bySlug, err := client.Templates.GetBySlug(ctx, slug, nil)
		if err != nil || bySlug.ID != templateID {
			t.Fatalf("getBySlug: %v", err)
		}
		page, err := client.Templates.ListVersions(ctx, templateID, &pinga.ListTemplateVersionsParams{Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		var versions []int
		for v, err := range page.All(ctx) {
			if err != nil {
				t.Fatal(err)
			}
			versions = append(versions, int(v.Version))
		}
		slices.Sort(versions)
		if !slices.Equal(versions, []int{1, 2}) {
			t.Errorf("versões = %v", versions)
		}
	})

	t.Run("envia, reaproveita a chave de idempotência e acompanha a entrega", func(t *testing.T) {
		params := &pinga.SendEmailParams{
			Template:  &pinga.TemplateRef{Slug: slug},
			Recipient: &pinga.Recipient{Email: tn.to, Name: pinga.String("Smoke")},
			Variables: pinga.Object{"nome": "Smoke"},
			Category:  "transactional",
		}
		key := pinga.WithIdempotencyKey("sdk-go-smoke-" + runID)
		first, err := client.Emails.Send(ctx, params, key)
		if err != nil {
			t.Fatal(err)
		}
		replay, err := client.Emails.Send(ctx, params, key)
		if err != nil || replay.DeliveryID != first.DeliveryID {
			t.Fatalf("replay = %+v, err = %v", replay, err)
		}
		d := waitFor(t, "a entrega sair da fila",
			func() (*pinga.Delivery, error) { return client.Deliveries.Get(ctx, first.DeliveryID) },
			func(d *pinga.Delivery) bool { return d.Status != "queued" })
		if d.Status != "sent" && d.Status != "delivered" {
			t.Errorf("status = %s", d.Status)
		}
		page, err := client.Deliveries.List(ctx, &pinga.ListDeliveriesParams{RecipientEmail: tn.to, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(page.Data, func(x pinga.DeliveryListItem) bool { return x.ID == first.DeliveryID }) {
			t.Error("entrega não aparece na listagem")
		}
	})

	t.Run("dispara um tipo de notificação", func(t *testing.T) {
		typeSlug := "sdk-go-smoke-" + runID
		_, err := client.Notifications.Create(ctx, &pinga.CreateNotificationTypeParams{
			Slug: typeSlug, Name: "SDK Go smoke", IsActive: pinga.Bool(true),
			Channels: []pinga.NotificationChannel{{Channel: "email", TemplateID: templateID}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.Notifications.Trigger(ctx, typeSlug, &pinga.TriggerNotificationParams{
			Recipient: pinga.TriggerRecipient{Email: tn.to}, Variables: pinga.Object{"nome": "Smoke"},
		}); err != nil {
			t.Fatal(err)
		}
		page, err := client.Notifications.List(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for nt, err := range page.All(ctx) {
			if err != nil {
				t.Fatal(err)
			}
			found = found || nt.Slug == typeSlug
		}
		if !found {
			t.Error("tipo criado não aparece na listagem")
		}
	})

	t.Run("gerencia supressões", func(t *testing.T) {
		email := "suprimido-" + runID + "@example.com"
		if _, err := client.Suppressions.Create(ctx, &pinga.CreateSuppressionParams{Email: email, Reason: "manual"}); err != nil {
			t.Fatal(err)
		}
		page, err := client.Suppressions.List(ctx, &pinga.ListSuppressionsParams{Search: email})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(page.Data, func(s pinga.Suppression) bool { return s.Email == email }) {
			t.Error("supressão não aparece na listagem")
		}
		if err := client.Suppressions.Delete(ctx, email); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("gerencia webhooks", func(t *testing.T) {
		created, err := client.Webhooks.Create(ctx, &pinga.CreateWebhookParams{URL: "https://example.com/sdk-go-smoke/" + runID, Events: []string{"email.delivered"}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(created.Secret, "whsec_") {
			t.Errorf("segredo sem prefixo whsec_")
		}
		got, err := client.Webhooks.Get(ctx, created.Webhook.ID)
		if err != nil || got.Webhook.ID != created.Webhook.ID {
			t.Fatalf("get: %v", err)
		}
		if err := client.Webhooks.Delete(ctx, created.Webhook.ID); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("devolve Problem Details como *pinga.Error", func(t *testing.T) {
		_, err := client.Templates.Get(ctx, "00000000-0000-7000-8000-000000000000", nil)
		var perr *pinga.Error
		if !errors.As(err, &perr) {
			t.Fatalf("err = %v", err)
		}
		if perr.Status != 404 || !regexp.MustCompile(`^https://pinga\.api\.br/errors/`).MatchString(perr.Type) || perr.TraceID == "" {
			t.Errorf("erro = %+v", perr)
		}
	})

	t.Run("recusa chave inválida com 401", func(t *testing.T) {
		anon, err := pinga.NewClient(pinga.WithAPIKey("pg_test_invalidinvalidinvalidinvalid00"), pinga.WithBaseURL(base))
		if err != nil {
			t.Fatal(err)
		}
		_, err = anon.Deliveries.List(ctx, nil)
		var perr *pinga.Error
		if !errors.As(err, &perr) || perr.Status != 401 {
			t.Fatalf("err = %v", err)
		}
		if strings.Contains(err.Error(), "pg_test_invalid") {
			t.Error("chave na mensagem do erro")
		}
	})
}
