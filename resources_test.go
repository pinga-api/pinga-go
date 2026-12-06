package pinga

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Cada método de recurso, chamado uma vez. O teste confere que juntos eles batem em todas as
// operações do registro, cada uma uma vez, com o método e o path certos.
func allCalls(c *Client) []func(ctx context.Context) error {
	e := func(_ any, err error) error { return err }
	return []func(ctx context.Context) error{
		func(ctx context.Context) error { return e(c.Emails.Send(ctx, sendParams())) },

		func(ctx context.Context) error {
			return e(c.Notifications.Create(ctx, &CreateNotificationTypeParams{Slug: "s", Name: "n"}))
		},
		func(ctx context.Context) error { return e(c.Notifications.List(ctx, nil)) },
		func(ctx context.Context) error { return e(c.Notifications.Get(ctx, "s")) },
		func(ctx context.Context) error {
			return e(c.Notifications.Update(ctx, "s", &UpdateNotificationTypeParams{Name: String("n")}))
		},
		func(ctx context.Context) error { return c.Notifications.Delete(ctx, "s") },
		func(ctx context.Context) error {
			return e(c.Notifications.Trigger(ctx, "s", &TriggerNotificationParams{Recipient: TriggerRecipient{Email: "a@b.c"}}))
		},

		func(ctx context.Context) error {
			return e(c.Templates.Create(ctx, &CreateTemplateParams{Slug: "s", Name: "n"}))
		},
		func(ctx context.Context) error { return e(c.Templates.List(ctx, nil)) },
		func(ctx context.Context) error { return e(c.Templates.Get(ctx, "t", nil)) },
		func(ctx context.Context) error { return e(c.Templates.GetBySlug(ctx, "s", nil)) },
		func(ctx context.Context) error { return e(c.Templates.Update(ctx, "t", &UpdateTemplateParams{})) },
		func(ctx context.Context) error { return c.Templates.Delete(ctx, "t", nil) },
		func(ctx context.Context) error { return e(c.Templates.DeletionPreflight(ctx, "t")) },
		func(ctx context.Context) error { return e(c.Templates.ListVersions(ctx, "t", nil)) },
		func(ctx context.Context) error { return e(c.Templates.Publish(ctx, "t", nil)) },
		func(ctx context.Context) error { return c.Templates.DiscardDraft(ctx, "t") },
		func(ctx context.Context) error { return e(c.Templates.Archive(ctx, "t", nil)) },
		func(ctx context.Context) error { return e(c.Templates.Unarchive(ctx, "t")) },
		func(ctx context.Context) error { return e(c.Templates.Preview(ctx, "t", nil)) },
		func(ctx context.Context) error { return e(c.Templates.DiffVersion(ctx, "t", 2, nil)) },
		func(ctx context.Context) error { return e(c.Templates.RestoreVersion(ctx, "t", 1, nil)) },
		func(ctx context.Context) error { return e(c.Templates.Export(ctx, "t", nil)) },
		func(ctx context.Context) error { return e(c.Templates.ExportVersion(ctx, "t", 1, nil)) },
		func(ctx context.Context) error { return e(c.Templates.Import(ctx, &TemplateExport{Version: "1"}, nil)) },

		func(ctx context.Context) error { return e(c.Deliveries.List(ctx, nil)) },
		func(ctx context.Context) error { return e(c.Deliveries.Get(ctx, "d")) },
		func(ctx context.Context) error { return e(c.Deliveries.Resend(ctx, "d", nil)) },
		func(ctx context.Context) error { return e(c.Deliveries.ListWebhookAttempts(ctx, "d", nil)) },

		func(ctx context.Context) error {
			return e(c.Webhooks.Create(ctx, &CreateWebhookParams{URL: "https://x", Events: []string{"email.delivered"}}))
		},
		func(ctx context.Context) error { return e(c.Webhooks.List(ctx, nil)) },
		func(ctx context.Context) error { return e(c.Webhooks.Get(ctx, "w")) },
		func(ctx context.Context) error { return e(c.Webhooks.Update(ctx, "w", &UpdateWebhookParams{})) },
		func(ctx context.Context) error { return c.Webhooks.Delete(ctx, "w") },
		func(ctx context.Context) error { return e(c.Webhooks.RotateSecret(ctx, "w")) },
		func(ctx context.Context) error { return e(c.Webhooks.Test(ctx, "w")) },
		func(ctx context.Context) error { return e(c.Webhooks.ListAttempts(ctx, "w", nil)) },
		func(ctx context.Context) error { return e(c.Webhooks.Reactivate(ctx, "w")) },
		func(ctx context.Context) error { return e(c.Webhooks.ReplayFailed(ctx, "w", nil)) },

		func(ctx context.Context) error {
			return e(c.Suppressions.Create(ctx, &CreateSuppressionParams{Email: "a@b.c", Reason: "manual"}))
		},
		func(ctx context.Context) error { return e(c.Suppressions.List(ctx, nil)) },
		func(ctx context.Context) error { return c.Suppressions.Delete(ctx, "a@b.c") },
	}
}

func TestResourcesCoverRegistryOnceEach(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{"data":[],"has_more":false}`})
	c, _ := newTestClient(t, f)
	for i, call := range allCalls(c) {
		if err := call(context.Background()); err != nil {
			t.Fatalf("chamada %d: %v", i, err)
		}
	}
	hits := map[string]int{}
	for _, r := range f.requests() {
		id := matchOperation(r.Method, r.Path)
		if id == "" {
			t.Errorf("requisição sem operação no registro: %s %s", r.Method, r.Path)
			continue
		}
		hits[id]++
		spec := Operations[id]
		if spec.Idempotent != (r.Header.Get("Idempotency-Key") != "") {
			t.Errorf("%s: Idempotency-Key = %q", id, r.Header.Get("Idempotency-Key"))
		}
	}
	for id := range Operations {
		if hits[id] != 1 {
			t.Errorf("%s chamada %d vezes", id, hits[id])
		}
	}
	if len(Operations) != 42 {
		t.Errorf("registro tem %d operações, o núcleo tem 42", len(Operations))
	}
}

// matchOperation acha a operação do registro para um método e path concretos. Templates literais
// (`/by-slug/`, `/import`) ganham de parâmetros.
func matchOperation(method, path string) string {
	best, bestScore := "", -1
	for id, spec := range Operations {
		if spec.Method != method {
			continue
		}
		pattern := "^" + regexp.MustCompile(`\\\{\w+\\\}`).ReplaceAllString(regexp.QuoteMeta(spec.Path), `[^/]+`) + "$"
		if regexp.MustCompile(pattern).MatchString(path) {
			score := len(spec.Path) - 10*strings.Count(spec.Path, "{")
			if score > bestScore {
				best, bestScore = id, score
			}
		}
	}
	return best
}

func TestSplitsQueryAndBody(t *testing.T) {
	f := newFakeAPI(t, reply{status: 202, body: sendOK})
	c, _ := newTestClient(t, f)
	p := sendParams()
	p.Test = true
	if _, err := c.Emails.Send(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	r := f.requests()[0]
	if r.Query != "test=true" || strings.Contains(r.Body, "test") {
		t.Errorf("query = %q, corpo = %s", r.Query, r.Body)
	}
	if r.Header.Get("Content-Type") != "application/json" {
		t.Errorf("Content-Type = %q", r.Header.Get("Content-Type"))
	}

	f2 := newFakeAPI(t, reply{status: 204})
	c2, _ := newTestClient(t, f2)
	if err := c2.Templates.Delete(context.Background(), "t", &DeleteTemplateParams{Reason: String("velho"), Force: true}); err != nil {
		t.Fatal(err)
	}
	r = f2.requests()[0]
	if r.Query != "force=true" || r.Body != `{"reason":"velho"}` {
		t.Errorf("query = %q, corpo = %s", r.Query, r.Body)
	}

	f3 := newFakeAPI(t, reply{status: 200, body: `{"subject":"s","html":"h"}`})
	c3, _ := newTestClient(t, f3)
	if _, err := c3.Templates.Preview(context.Background(), "t", &PreviewTemplateParams{Variables: Object{"nome": "Ana"}, Version: 2, UseDraft: true}); err != nil {
		t.Fatal(err)
	}
	r = f3.requests()[0]
	if r.Query != "use_draft=true&version=2" || r.Body != `{"variables":{"nome":"Ana"}}` {
		t.Errorf("query = %q, corpo = %s", r.Query, r.Body)
	}

	f4 := newFakeAPI(t, reply{status: 201, body: `{"template":{"id":"t"},"warnings":[]}`})
	c4, _ := newTestClient(t, f4)
	if _, err := c4.Templates.Import(context.Background(), &TemplateExport{Version: "1"}, &ImportTemplateOptions{Slug: "novo"}); err != nil {
		t.Fatal(err)
	}
	if q := f4.requests()[0].Query; q != "slug=novo" {
		t.Errorf("query = %q", q)
	}
}

func TestNoBodyWhenParamsNil(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{"id":"t"}`})
	c, _ := newTestClient(t, f)
	if _, err := c.Templates.Publish(context.Background(), "t", nil); err != nil {
		t.Fatal(err)
	}
	r := f.requests()[0]
	if r.Body != "" || r.Header.Get("Content-Type") != "" {
		t.Errorf("corpo = %q, Content-Type = %q", r.Body, r.Header.Get("Content-Type"))
	}
}

func TestQueryDatesAreISO8601(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{"data":[],"has_more":false}`})
	c, _ := newTestClient(t, f)
	after := time.Date(2026, 12, 1, 9, 30, 0, 0, time.FixedZone("BRT", -3*3600))
	if _, err := c.Deliveries.List(context.Background(), &ListDeliveriesParams{CreatedAfter: after}); err != nil {
		t.Fatal(err)
	}
	q, _ := url.ParseQuery(f.requests()[0].Query)
	if got := q.Get("created_after"); got != "2026-12-01T12:30:00Z" {
		t.Errorf("created_after = %q", got)
	}
}

func TestNoContentReturnsNil(t *testing.T) {
	f := newFakeAPI(t, reply{status: 204})
	c, _ := newTestClient(t, f)
	if err := c.Webhooks.Delete(context.Background(), "w"); err != nil {
		t.Fatal(err)
	}
}

func TestSendEmailBodyIsWireFormat(t *testing.T) {
	f := newFakeAPI(t, reply{status: 202, body: sendOK})
	c, _ := newTestClient(t, f)
	_, err := c.Emails.Send(context.Background(), &SendEmailParams{
		From:     &Address{Address: "no-reply@x.com", Name: String("X")},
		To:       &Address{Address: "ana@x.com"},
		Subject:  "Recibo",
		HTML:     "<p>oi</p>",
		Category: "transactional",
	})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(f.requests()[0].Body), &got); err != nil {
		t.Fatal(err)
	}
	if got["subject"] != "Recibo" || got["html"] != "<p>oi</p>" || got["from"].(map[string]any)["name"] != "X" {
		t.Errorf("corpo = %v", got)
	}
	if _, ok := got["template"]; ok {
		t.Error("campo vazio não devia ir no corpo")
	}
}
