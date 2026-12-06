package pinga

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

const sendOK = `{"delivery_id":"d_1","status":"queued"}`

func sendParams() *SendEmailParams {
	return &SendEmailParams{Template: &TemplateRef{Slug: "boas_vindas"}, Recipient: &Recipient{Email: "ana@exemplo.com.br"}}
}

// ---- Autenticação e identificação

func TestBearerAndUserAgent(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{"data":[],"has_more":false}`})
	c, _ := newTestClient(t, f)
	if _, err := c.Deliveries.List(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	r := f.requests()[0]
	if got := r.Header.Get("Authorization"); got != "Bearer "+testKey {
		t.Errorf("Authorization = %q", got)
	}
	if got := r.Header.Get("User-Agent"); got != "pinga-go/"+Version {
		t.Errorf("User-Agent = %q", got)
	}
	if r.Header.Get("Accept") != "application/json" {
		t.Errorf("Accept = %q", r.Header.Get("Accept"))
	}
}

func TestReadsEnv(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{"data":[],"has_more":false}`})
	t.Setenv("PINGA_API_KEY", "pg_test_doambiente")
	t.Setenv("PINGA_BASE_URL", f.srv.URL+"/")
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL() != f.srv.URL {
		t.Errorf("BaseURL = %q", c.BaseURL())
	}
	if _, err := c.Suppressions.List(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if got := f.requests()[0].Header.Get("Authorization"); got != "Bearer pg_test_doambiente" {
		t.Errorf("Authorization = %q", got)
	}
}

func TestDefaultBaseURL(t *testing.T) {
	t.Setenv("PINGA_BASE_URL", "")
	c, err := NewClient(WithAPIKey("k"))
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL() != DefaultBaseURL {
		t.Errorf("BaseURL = %q", c.BaseURL())
	}
}

func TestRefusesClientWithoutKey(t *testing.T) {
	t.Setenv("PINGA_API_KEY", "")
	if _, err := NewClient(); err == nil {
		t.Fatal("esperava erro sem API key")
	}
}

func TestAuthorizationCannotBeOverridden(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{"id":"t"}`})
	c, _ := newTestClient(t, f, WithDefaultHeader("Authorization", "Bearer outro"))
	_, err := c.Templates.Get(context.Background(), "t", nil, WithHeader("Authorization", "Bearer outra"), WithHeader("X-Extra", "1"))
	if err != nil {
		t.Fatal(err)
	}
	r := f.requests()[0]
	if r.Header.Get("Authorization") != "Bearer "+testKey {
		t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
	}
	if r.Header.Get("X-Extra") != "1" {
		t.Errorf("header da chamada não chegou")
	}
}

func TestQueryAndPathEncoding(t *testing.T) {
	f := newFakeAPI(t, reply{status: 204})
	c, _ := newTestClient(t, f)
	if err := c.Suppressions.Delete(context.Background(), "ana+teste/x@exemplo.com"); err != nil {
		t.Fatal(err)
	}
	if got := f.requests()[0].Path; got != "/v1/suppressions/ana+teste%2Fx@exemplo.com" {
		t.Errorf("path = %q", got)
	}

	f2 := newFakeAPI(t, reply{status: 200, body: `{"data":[],"has_more":false}`})
	c2, _ := newTestClient(t, f2)
	_, err := c2.Templates.List(context.Background(), &ListTemplatesParams{Search: "a b&c", Limit: 10, IsActive: Bool(false)})
	if err != nil {
		t.Fatal(err)
	}
	if got := f2.requests()[0].Query; got != "is_active=false&limit=10&search=a+b%26c" {
		t.Errorf("query = %q", got)
	}
}

func TestMissingPathParam(t *testing.T) {
	f := newFakeAPI(t)
	c, _ := newTestClient(t, f)
	if _, err := c.Deliveries.Get(context.Background(), ""); err == nil || !strings.Contains(err.Error(), "id") {
		t.Fatalf("err = %v", err)
	}
	if len(f.requests()) != 0 {
		t.Error("não devia chamar a API")
	}
}

// ---- Idempotência

func TestUsesCallerIdempotencyKey(t *testing.T) {
	f := newFakeAPI(t, reply{status: 202, body: sendOK})
	c, _ := newTestClient(t, f)
	if _, err := c.Emails.Send(context.Background(), sendParams(), WithIdempotencyKey("pedido-1")); err != nil {
		t.Fatal(err)
	}
	if got := f.requests()[0].Header.Get("Idempotency-Key"); got != "pedido-1" {
		t.Errorf("Idempotency-Key = %q", got)
	}
}

func TestGeneratesOneKeyPerLogicalCall(t *testing.T) {
	f := newFakeAPI(t, reply{status: 202, body: sendOK})
	c, _ := newTestClient(t, f)
	for range 2 {
		if _, err := c.Emails.Send(context.Background(), sendParams()); err != nil {
			t.Fatal(err)
		}
	}
	r := f.requests()
	k1, k2 := r[0].Header.Get("Idempotency-Key"), r[1].Header.Get("Idempotency-Key")
	if !uuidRe.MatchString(k1) || !uuidRe.MatchString(k2) || k1 == k2 {
		t.Errorf("chaves = %q, %q", k1, k2)
	}
}

func TestReusesKeyAcrossRetries(t *testing.T) {
	f := newFakeAPI(t, reply{status: 503, body: `{}`}, reply{status: 500, body: `{}`}, reply{status: 202, body: sendOK})
	c, _ := newTestClient(t, f)
	res, err := c.Emails.Send(context.Background(), sendParams())
	if err != nil {
		t.Fatal(err)
	}
	if res.DeliveryID != "d_1" {
		t.Errorf("DeliveryID = %q", res.DeliveryID)
	}
	r := f.requests()
	if len(r) != 3 {
		t.Fatalf("tentativas = %d", len(r))
	}
	for _, req := range r[1:] {
		if req.Header.Get("Idempotency-Key") != r[0].Header.Get("Idempotency-Key") || req.Body != r[0].Body {
			t.Error("retentativa mudou chave ou corpo")
		}
	}
}

func TestRefusesKeyOnNonIdempotentOperation(t *testing.T) {
	f := newFakeAPI(t)
	c, _ := newTestClient(t, f)
	_, err := c.Webhooks.Create(context.Background(), &CreateWebhookParams{URL: "https://x", Events: []string{"email.delivered"}}, WithIdempotencyKey("k"))
	if err == nil || !strings.Contains(err.Error(), "não aceita Idempotency-Key") {
		t.Fatalf("err = %v", err)
	}
	if len(f.requests()) != 0 {
		t.Error("não devia chamar a API")
	}
}

func TestNonIdempotentWriteHasNoKeyAndNoRetry(t *testing.T) {
	f := newFakeAPI(t, reply{status: 503, body: `{}`})
	c, _ := newTestClient(t, f)
	_, err := c.Suppressions.Create(context.Background(), &CreateSuppressionParams{Email: "a@b.c", Reason: "manual"})
	var perr *Error
	if !errors.As(err, &perr) || perr.Status != 503 {
		t.Fatalf("err = %v", err)
	}
	r := f.requests()
	if len(r) != 1 {
		t.Errorf("tentativas = %d", len(r))
	}
	if r[0].Header.Get("Idempotency-Key") != "" {
		t.Error("não devia mandar Idempotency-Key")
	}
}

// ---- Retry

func TestRetryAfterSecondsOn429(t *testing.T) {
	f := newFakeAPI(t, reply{status: 429, body: `{}`, headers: map[string]string{"Retry-After": "3"}}, reply{status: 200, body: `{"data":[],"has_more":false}`})
	c, s := newTestClient(t, f)
	if _, err := c.Deliveries.List(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(s.d) != 1 || s.d[0] != 3*time.Second {
		t.Errorf("esperas = %v", s.d)
	}
}

func TestRetryAfterHTTPDate(t *testing.T) {
	when := time.Now().Add(10 * time.Second).UTC().Format(http.TimeFormat)
	f := newFakeAPI(t, reply{status: 429, body: `{}`, headers: map[string]string{"Retry-After": when}}, reply{status: 200, body: `{"id":"x"}`})
	c, s := newTestClient(t, f)
	if _, err := c.Deliveries.Get(context.Background(), "x"); err != nil {
		t.Fatal(err)
	}
	if len(s.d) != 1 || s.d[0] < 8*time.Second || s.d[0] > 11*time.Second {
		t.Errorf("esperas = %v", s.d)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	cases := map[string]time.Duration{"0": 0, "1.5": 1500 * time.Millisecond, "60": 60 * time.Second, "120": retryAfterTooLong, "9999999999": retryAfterTooLong, "99999999999999999999999": retryAfterTooLong, "Sat, 05 Dec 2099 12:00:00 GMT": retryAfterTooLong, "Sat, 05 Dec 2026 12:00:30 GMT": 30 * time.Second, "Sat, 05 Dec 2026 11:00:00 GMT": 0}
	for in, want := range cases {
		got, ok := parseRetryAfter(in, now)
		if !ok || got != want {
			t.Errorf("parseRetryAfter(%q) = %v, %v; quer %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "  ", "amanhã", "-1"} {
		if _, ok := parseRetryAfter(in, now); ok {
			t.Errorf("parseRetryAfter(%q) devia falhar", in)
		}
	}
}

func TestLongRetryAfterReturns429(t *testing.T) {
	f := newFakeAPI(t, reply{status: 429, body: `{"type":"https://pinga.api.br/errors/rate-limited"}`, headers: map[string]string{"Retry-After": "120"}})
	c, s := newTestClient(t, f)
	_, err := c.Deliveries.Get(context.Background(), "x")
	var perr *Error
	if !errors.As(err, &perr) || perr.Status != 429 {
		t.Fatalf("err = %v", err)
	}
	if len(f.requests()) != 1 || len(s.d) != 0 {
		t.Errorf("tentativas = %d, esperas = %v", len(f.requests()), s.d)
	}
}

func TestExponentialBackoffWithJitter(t *testing.T) {
	f := newFakeAPI(t, reply{status: 500, body: `{}`})
	c, s := newTestClient(t, f, WithMaxRetries(5))
	_, _ = c.Deliveries.Get(context.Background(), "x")
	if len(s.d) != 5 {
		t.Fatalf("esperas = %v", s.d)
	}
	for i, d := range s.d {
		ceiling := min(maxDelay, baseDelay<<i)
		if d < ceiling/2 || d > ceiling {
			t.Errorf("espera %d = %v, fora de [%v, %v]", i, d, ceiling/2, ceiling)
		}
	}
	for range 50 {
		if b := backoff(10); b < maxDelay/2 || b > maxDelay {
			t.Fatalf("backoff(10) = %v", b)
		}
	}
}

func TestStopsAfterMaxRetries(t *testing.T) {
	f := newFakeAPI(t, reply{status: 502, body: `{"title":"Bad Gateway","trace_id":"tr_last"}`})
	c, _ := newTestClient(t, f)
	_, err := c.Deliveries.Get(context.Background(), "x")
	var perr *Error
	if !errors.As(err, &perr) || perr.Status != 502 || perr.TraceID != "tr_last" {
		t.Fatalf("err = %v", err)
	}
	if n := len(f.requests()); n != 3 {
		t.Errorf("tentativas = %d, quer 3 (1 + 2 retentativas)", n)
	}
}

func TestRetries409IdempotencyInProgress(t *testing.T) {
	f := newFakeAPI(t, reply{status: 409, body: `{"type":"https://pinga.api.br/errors/idempotency-in-progress"}`}, reply{status: 202, body: sendOK})
	c, _ := newTestClient(t, f)
	if _, err := c.Emails.Send(context.Background(), sendParams()); err != nil {
		t.Fatal(err)
	}
	if n := len(f.requests()); n != 2 {
		t.Errorf("tentativas = %d", n)
	}
}

func TestNoRetryOn4xx(t *testing.T) {
	for _, status := range []int{400, 401, 404, 409, 422} {
		f := newFakeAPI(t, reply{status: status, body: `{"type":"https://pinga.api.br/errors/x"}`})
		c, _ := newTestClient(t, f)
		_, err := c.Emails.Send(context.Background(), sendParams())
		var perr *Error
		if !errors.As(err, &perr) || perr.Status != status {
			t.Fatalf("err = %v", err)
		}
		if n := len(f.requests()); n != 1 {
			t.Errorf("status %d: tentativas = %d", status, n)
		}
	}
}

func TestMaxRetriesZero(t *testing.T) {
	f := newFakeAPI(t, reply{status: 503, body: `{}`})
	c, _ := newTestClient(t, f, WithMaxRetries(0))
	_, _ = c.Deliveries.Get(context.Background(), "x")
	if n := len(f.requests()); n != 1 {
		t.Errorf("tentativas = %d", n)
	}
	f2 := newFakeAPI(t, reply{status: 503, body: `{}`})
	c2, _ := newTestClient(t, f2)
	_, _ = c2.Deliveries.Get(context.Background(), "x", WithRequestMaxRetries(0))
	if n := len(f2.requests()); n != 1 {
		t.Errorf("por chamada: tentativas = %d", n)
	}
}

func TestNoRetryWhenCallerCancels(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{}`, delay: 2 * time.Second})
	c, s := newTestClient(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	_, err := c.Deliveries.Get(ctx, "x")
	var perr *Error
	if !errors.As(err, &perr) || perr.Type != ErrTypeAborted {
		t.Fatalf("err = %v", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Error("devia embrulhar context.Canceled")
	}
	if len(s.d) != 0 || len(f.requests()) != 1 {
		t.Errorf("esperas = %v, tentativas = %d", s.d, len(f.requests()))
	}

	// Contexto já cancelado: nem chega a chamar.
	f2 := newFakeAPI(t)
	c2, _ := newTestClient(t, f2)
	_, err = c2.Deliveries.Get(ctx, "x")
	if !errors.As(err, &perr) || perr.Type != ErrTypeAborted || len(f2.requests()) != 0 {
		t.Fatalf("err = %v, tentativas = %d", err, len(f2.requests()))
	}
}

func TestTimeoutIsRetried(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{}`, delay: 2 * time.Second})
	c, s := newTestClient(t, f, WithTimeout(30*time.Millisecond), WithMaxRetries(1))
	_, err := c.Deliveries.Get(context.Background(), "x")
	var perr *Error
	if !errors.As(err, &perr) || perr.Type != ErrTypeTimeout || perr.Status != 0 {
		t.Fatalf("err = %v", err)
	}
	if len(f.requests()) != 2 || len(s.d) != 1 {
		t.Errorf("tentativas = %d, esperas = %v", len(f.requests()), s.d)
	}
}

func TestConnectionErrorIsRetried(t *testing.T) {
	f := newFakeAPI(t)
	url := f.srv.URL
	f.srv.Close()
	c, err := NewClient(WithAPIKey(testKey), WithBaseURL(url))
	if err != nil {
		t.Fatal(err)
	}
	s := &sleeps{}
	c.sleep = s.sleep
	_, err = c.Deliveries.Get(context.Background(), "x")
	var perr *Error
	if !errors.As(err, &perr) || perr.Type != ErrTypeConnection {
		t.Fatalf("err = %v", err)
	}
	if len(s.d) != 2 {
		t.Errorf("esperas = %v", s.d)
	}
	if strings.Contains(err.Error(), testKey) {
		t.Error("chave na mensagem")
	}
}

// ---- Erros

func TestProblemDetailsFields(t *testing.T) {
	body := `{"type":"https://pinga.api.br/errors/validation","title":"Requisição inválida","status":422,"detail":"Campos inválidos","instance":"/v1/emails","trace_id":"tr_123","error":"template_variables_missing","errors":{"recipient.email":["obrigatório"]},"variable_errors":[{"name":"nome","code":"missing","message":"ausente"}],"campo_novo":1}`
	f := newFakeAPI(t, reply{status: 422, body: body})
	c, _ := newTestClient(t, f)
	_, err := c.Emails.Send(context.Background(), sendParams())
	var perr *Error
	if !errors.As(err, &perr) {
		t.Fatalf("err = %v", err)
	}
	if perr.Type != "https://pinga.api.br/errors/validation" || perr.Status != 422 || perr.Title != "Requisição inválida" ||
		perr.Detail != "Campos inválidos" || perr.Instance != "/v1/emails" || perr.TraceID != "tr_123" || perr.Code != "template_variables_missing" {
		t.Errorf("campos = %+v", perr)
	}
	if fe := perr.FieldErrors(); len(fe["recipient.email"]) != 1 {
		t.Errorf("FieldErrors = %v", fe)
	}
	if perr.RenderErrors() != nil {
		t.Error("RenderErrors devia ser nil para mapa")
	}
	if len(perr.VariableErrors) != 1 || perr.VariableErrors[0].Name != "nome" {
		t.Errorf("VariableErrors = %v", perr.VariableErrors)
	}
	if perr.Error() != "pinga: 422 Requisição inválida: Campos inválidos" {
		t.Errorf("Error() = %q", perr.Error())
	}
}

func TestRenderErrors(t *testing.T) {
	f := newFakeAPI(t, reply{status: 422, body: `{"type":"https://pinga.api.br/errors/template-render","errors":[{"stage":"liquid","line":3,"column":7,"message":"tag desconhecida"}]}`})
	c, _ := newTestClient(t, f)
	_, err := c.Templates.Preview(context.Background(), "t", nil)
	var perr *Error
	if !errors.As(err, &perr) {
		t.Fatal(err)
	}
	re := perr.RenderErrors()
	if len(re) != 1 || re[0].Stage != "liquid" || *re[0].Line != 3 {
		t.Errorf("RenderErrors = %+v", re)
	}
}

func TestNonJSONErrorBody(t *testing.T) {
	f := newFakeAPI(t, reply{status: 400, body: "<html>bad gateway</html>"})
	c, _ := newTestClient(t, f)
	_, err := c.Emails.Send(context.Background(), sendParams())
	var perr *Error
	if !errors.As(err, &perr) || perr.Type != "about:blank" || perr.Title != "Bad Request" || perr.Detail != "<html>bad gateway</html>" {
		t.Fatalf("err = %#v", err)
	}
}

func TestInvalidJSONSuccess(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: "não é json"})
	c, _ := newTestClient(t, f)
	_, err := c.Deliveries.Get(context.Background(), "x")
	var perr *Error
	if !errors.As(err, &perr) || perr.Type != ErrTypeInvalidResponse {
		t.Fatalf("err = %v", err)
	}
}

func TestAPIKeyNeverInErrorMessage(t *testing.T) {
	f := newFakeAPI(t, reply{status: 401, body: `{"type":"https://pinga.api.br/errors/unauthorized","title":"Não autorizado"}`})
	c, _ := newTestClient(t, f)
	_, err := c.Deliveries.List(context.Background(), nil)
	if err == nil || strings.Contains(err.Error(), testKey) || strings.Contains(err.Error(), "segredo") {
		t.Fatalf("err = %v", err)
	}
}

// ---- Compatibilidade

func TestIgnoresUnknownFields(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{"id":"d_1","status":"delivered","campo_novo":{"x":[1,2]},"recipient":{"email":"a@b.c","outro":true}}`})
	c, _ := newTestClient(t, f)
	d, err := c.Deliveries.Get(context.Background(), "d_1")
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "d_1" || d.Status != "delivered" || d.Recipient.Email != "a@b.c" {
		t.Errorf("delivery = %+v", d)
	}
}

func TestFlexInt(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{"webhook":{"id":"w","consecutive_failures":"3"},"recent_attempts":[{"attempt_number":2,"status_code":null}]}`})
	c, _ := newTestClient(t, f)
	w, err := c.Webhooks.Get(context.Background(), "w")
	if err != nil {
		t.Fatal(err)
	}
	if w.Webhook.ConsecutiveFailures != 3 || w.RecentAttempts[0].AttemptNumber != 2 || w.RecentAttempts[0].StatusCode != 0 {
		t.Errorf("webhook = %+v", w)
	}
}

func TestUUIDv4(t *testing.T) {
	for range 20 {
		if u := newUUID(); !uuidRe.MatchString(u) {
			t.Fatalf("uuid = %q", u)
		}
	}
}

func TestHugeRetryAfterReturns429WithoutRetry(t *testing.T) {
	for _, v := range []string{"9999999999", "99999999999999999999999"} {
		f := newFakeAPI(t, reply{status: 429, body: `{}`, headers: map[string]string{"Retry-After": v}})
		c, s := newTestClient(t, f)
		_, err := c.Deliveries.Get(context.Background(), "x")
		var perr *Error
		if !errors.As(err, &perr) || perr.Status != 429 || len(f.requests()) != 1 || len(s.d) != 0 {
			t.Errorf("%s: err = %v, tentativas = %d, esperas = %v", v, err, len(f.requests()), s.d)
		}
	}
}

func TestClientFormattingRedactsKey(t *testing.T) {
	c, err := NewClient(WithAPIKey("pg_live_SECRETSECRET"), WithBaseURL("https://api.pinga.api.br"))
	if err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		for _, arg := range []any{c, *c, struct{ C *Client }{c}} {
			out := fmt.Sprintf(verb, arg)
			if strings.Contains(out, "SECRET") {
				t.Errorf("%s de %T vazou a chave: %s", verb, arg, out)
			}
		}
	}
	if !strings.Contains(c.String(), "REDACTED") {
		t.Errorf("String() = %q", c.String())
	}
}

func TestValidatesAPIKey(t *testing.T) {
	for _, k := range []string{"pg_live_x\n", "not a key", "pg_live_\tx", "pg_live_ç"} {
		_, err := NewClient(WithAPIKey(k), WithBaseURL("https://api.pinga.api.br"))
		if err == nil {
			t.Errorf("%q aceita", k)
			continue
		}
		if strings.Contains(err.Error(), k) || strings.Contains(err.Error(), "pg_live") {
			t.Errorf("mensagem repete a chave: %v", err)
		}
	}
}

func TestValidatesBaseURL(t *testing.T) {
	bad := []string{"http://evil.com", "https://user:pw@x.com", "https://localhost.evil.com?x=1#f", "http://localhost.evil.com",
		"https://x.com?a=1", "https://x.com#f", "ftp://x.com", "x.com", "https://", "http://127.0.0.2"}
	for _, u := range bad {
		if _, err := NewClient(WithAPIKey("k"), WithBaseURL(u)); err == nil {
			t.Errorf("%q aceita", u)
		}
	}
	good := []string{"https://api.pinga.api.br", "https://x.com/base/", "http://localhost:8080", "http://127.0.0.1:9", "http://[::1]:8080"}
	for _, u := range good {
		if _, err := NewClient(WithAPIKey("k"), WithBaseURL(u)); err != nil {
			t.Errorf("%q recusada: %v", u, err)
		}
	}
	t.Setenv("PINGA_BASE_URL", "http://evil.com")
	if _, err := NewClient(WithAPIKey("k")); err == nil {
		t.Error("PINGA_BASE_URL http aceita")
	}
}
