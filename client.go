// Package pinga é o SDK oficial em Go da Pinga, API de email transacional.
//
//	client, err := pinga.NewClient() // lê PINGA_API_KEY
//	res, err := client.Emails.Send(ctx, &pinga.SendEmailParams{...}, pinga.WithIdempotencyKey("pedido-123"))
//
// Toda chamada recebe um context.Context como primeiro parâmetro. Toda falha é um *pinga.Error,
// que se recupera com errors.As.
package pinga

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL é a URL da API usada quando nem a opção nem PINGA_BASE_URL a definem.
const DefaultBaseURL = "https://api.pinga.api.br"

const (
	defaultTimeout    = 30 * time.Second
	defaultMaxRetries = 2
	baseDelay         = 500 * time.Millisecond
	maxDelay          = 8 * time.Second
	// Retry-After acima disso não é esperado: o erro sobe para o chamador decidir.
	maxRetryAfter          = 60 * time.Second
	idempotencyInProgress  = "https://pinga.api.br/errors/idempotency-in-progress"
	maxErrorBodySnippetLen = 500
)

// Client é o cliente da API da Pinga. É seguro para uso concorrente.
type Client struct {
	Emails        *EmailsService
	Notifications *NotificationsService
	Templates     *TemplatesService
	Deliveries    *DeliveriesService
	Webhooks      *WebhooksService
	Suppressions  *SuppressionsService

	baseURL        string
	apiKey         secret
	maxRetries     int
	timeout        time.Duration
	httpClient     *http.Client
	defaultHeaders http.Header
	// sleep é trocável nos testes para não esperar o backoff de verdade.
	sleep func(ctx context.Context, d time.Duration) error
}

// Option configura o Client em NewClient.
type Option func(*Client)

// WithAPIKey define a API key (`pg_live_...` ou `pg_test_...`). Sem ela, vale PINGA_API_KEY.
func WithAPIKey(key string) Option { return func(c *Client) { c.apiKey = secret(key) } }

// WithBaseURL troca a URL da API. Padrão: PINGA_BASE_URL ou https://api.pinga.api.br.
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = u } }

// WithHTTPClient usa um *http.Client próprio (proxy, transporte, instrumentação).
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

// WithMaxRetries define as retentativas automáticas por chamada (padrão 2). Só valem para
// operação idempotente.
func WithMaxRetries(n int) Option { return func(c *Client) { c.maxRetries = n } }

// WithTimeout define o tempo máximo de cada tentativa (padrão 30s).
func WithTimeout(d time.Duration) Option { return func(c *Client) { c.timeout = d } }

// WithDefaultHeader acrescenta um header enviado em toda requisição.
func WithDefaultHeader(key, value string) Option {
	return func(c *Client) { c.defaultHeaders.Set(key, value) }
}

// NewClient cria o cliente. Falha só quando não há API key.
func NewClient(opts ...Option) (*Client, error) {
	c := &Client{
		maxRetries:     defaultMaxRetries,
		timeout:        defaultTimeout,
		defaultHeaders: http.Header{},
		sleep:          sleepCtx,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.apiKey == "" {
		c.apiKey = secret(os.Getenv("PINGA_API_KEY"))
	}
	if c.apiKey == "" {
		return nil, errors.New("pinga: API key ausente: use WithAPIKey ou defina PINGA_API_KEY")
	}
	if !apiKeyPattern.MatchString(string(c.apiKey)) {
		// A mensagem nunca repete a chave.
		return nil, errors.New("pinga: API key inválida: só caracteres ASCII visíveis, sem espaço nem quebra de linha")
	}
	if c.baseURL == "" {
		c.baseURL = os.Getenv("PINGA_BASE_URL")
	}
	if c.baseURL == "" {
		c.baseURL = DefaultBaseURL
	}
	c.baseURL = strings.TrimRight(c.baseURL, "/")
	if err := validateBaseURL(c.baseURL); err != nil {
		return nil, err
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{}
	}
	if c.maxRetries < 0 {
		c.maxRetries = 0
	}
	c.Emails = &EmailsService{c}
	c.Notifications = &NotificationsService{c}
	c.Templates = &TemplatesService{c}
	c.Deliveries = &DeliveriesService{c}
	c.Webhooks = &WebhooksService{c}
	c.Suppressions = &SuppressionsService{c}
	return c, nil
}

var apiKeyPattern = regexp.MustCompile(`\A[\x21-\x7E]+\z`)

// validateBaseURL exige https (http só em loopback: 127.0.0.1, ::1 ou localhost exato), sem
// credenciais, query nem fragmento: a URL recebe o header Authorization.
func validateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return errors.New("pinga: base URL inválida")
	}
	if u.User != nil {
		return errors.New("pinga: base URL não pode ter credenciais (user:senha@)")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("pinga: base URL não pode ter query nem fragmento")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		switch u.Hostname() {
		case "127.0.0.1", "::1", "localhost":
			return nil
		}
		return errors.New("pinga: base URL precisa ser https (http só em loopback)")
	}
	return errors.New("pinga: base URL precisa ser https")
}

// secret guarda a API key e se redige em qualquer formatação, mesmo quando o Client é
// formatado por valor ou dentro de outra struct.
type secret string

func (secret) String() string               { return "[REDACTED]" }
func (secret) GoString() string             { return `"[REDACTED]"` }
func (secret) Format(f fmt.State, _ rune)   { _, _ = io.WriteString(f, "[REDACTED]") }
func (secret) MarshalText() ([]byte, error) { return []byte("[REDACTED]"), nil }

// String redige a API key: o Client pode ir parar em log sem vazar a chave.
// Receptor por valor: vale para *Client e para Client formatado por valor.
func (c Client) String() string {
	return fmt.Sprintf("pinga.Client{baseURL: %q, apiKey: [REDACTED]}", c.baseURL)
}

// GoString redige a API key em %#v.
func (c Client) GoString() string { return c.String() }

// Format redige a API key em qualquer verbo (%v, %+v, %#v, %s, %q...).
func (c Client) Format(f fmt.State, verb rune) {
	if verb == 'q' {
		fmt.Fprintf(f, "%q", c.String())
		return
	}
	_, _ = io.WriteString(f, c.String())
}

// BaseURL devolve a URL da API em uso, sem barra final.
func (c *Client) BaseURL() string { return c.baseURL }

// RequestOption ajusta uma chamada.
type RequestOption func(*requestConfig)

type requestConfig struct {
	idempotencyKey string
	maxRetries     *int
	timeout        time.Duration
	headers        http.Header
}

// WithIdempotencyKey define a chave de idempotência desta chamada. Prefira uma derivada do seu
// domínio (ex.: `pedido-123-recibo`): ela protege também contra o reenvio do seu próprio
// processo. Sem ela, o SDK gera uma por chamada e reaproveita a mesma em todas as retentativas.
func WithIdempotencyKey(key string) RequestOption {
	return func(r *requestConfig) { r.idempotencyKey = key }
}

// WithRequestMaxRetries troca as retentativas automáticas desta chamada.
func WithRequestMaxRetries(n int) RequestOption {
	return func(r *requestConfig) { r.maxRetries = &n }
}

// WithRequestTimeout troca o tempo máximo de cada tentativa desta chamada.
func WithRequestTimeout(d time.Duration) RequestOption {
	return func(r *requestConfig) { r.timeout = d }
}

// WithHeader acrescenta um header a esta chamada. Não substitui Authorization.
func WithHeader(key, value string) RequestOption {
	return func(r *requestConfig) {
		if r.headers == nil {
			r.headers = http.Header{}
		}
		r.headers.Set(key, value)
	}
}

type call struct {
	path  map[string]string
	query url.Values
	body  any
}

// request faz a chamada de uma operação do registro e decodifica a resposta em out (pode ser nil).
func (c *Client) request(ctx context.Context, operationID string, args call, out any, opts []RequestOption) error {
	spec, ok := Operations[operationID]
	if !ok {
		return fmt.Errorf("pinga: operação desconhecida: %s", operationID)
	}
	cfg := requestConfig{}
	for _, opt := range opts {
		opt(&cfg)
	}
	if cfg.idempotencyKey != "" && !spec.Idempotent {
		return fmt.Errorf("pinga: a operação %s não aceita Idempotency-Key", operationID)
	}

	target, err := c.buildURL(spec.Path, args.path, args.query)
	if err != nil {
		return err
	}

	headers := http.Header{}
	headers.Set("Accept", "application/json")
	headers.Set("User-Agent", "pinga-go/"+Version)
	for k, v := range c.defaultHeaders {
		headers[k] = append([]string(nil), v...)
	}
	for k, v := range cfg.headers {
		headers[k] = append([]string(nil), v...)
	}
	headers.Set("Authorization", "Bearer "+string(c.apiKey))
	// Uma chave por chamada lógica, decidida antes do laço: toda retentativa reusa a mesma, e é
	// isso que impede o reenvio de virar um segundo email.
	if spec.Idempotent {
		key := cfg.idempotencyKey
		if key == "" {
			key = newUUID()
		}
		headers.Set("Idempotency-Key", key)
	}
	var body []byte
	if args.body != nil {
		body, err = json.Marshal(args.body)
		if err != nil {
			return fmt.Errorf("pinga: corpo da requisição não serializa em JSON: %w", err)
		}
		headers.Set("Content-Type", "application/json")
	}

	maxRetries := 0
	if spec.Method == http.MethodGet || spec.Idempotent {
		maxRetries = c.maxRetries
		if cfg.maxRetries != nil {
			maxRetries = max(0, *cfg.maxRetries)
		}
	}
	timeout := c.timeout
	if cfg.timeout > 0 {
		timeout = cfg.timeout
	}

	for attempt := 0; ; attempt++ {
		canRetry := attempt < maxRetries
		status, respHeader, respBody, err := c.do(ctx, spec.Method, target, headers, body, timeout)
		if err != nil {
			var pe *Error
			if errors.As(err, &pe) && pe.Type != ErrTypeAborted && canRetry {
				if serr := c.sleep(ctx, backoff(attempt)); serr != nil {
					return abortedError(serr)
				}
				continue
			}
			return err
		}
		if status >= 200 && status < 300 {
			return decodeSuccess(status, respHeader, respBody, out)
		}
		apiErr := errorFromResponse(status, respHeader, respBody)
		if canRetry && shouldRetry(apiErr) {
			retryAfter, has := parseRetryAfter(respHeader.Get("Retry-After"), time.Now())
			if !has || retryAfter <= maxRetryAfter {
				wait := backoff(attempt)
				if has {
					wait = retryAfter
				}
				if serr := c.sleep(ctx, wait); serr != nil {
					return abortedError(serr)
				}
				continue
			}
		}
		return apiErr
	}
}

func (c *Client) do(ctx context.Context, method, target string, headers http.Header, body []byte, timeout time.Duration) (int, http.Header, []byte, error) {
	if err := ctx.Err(); err != nil {
		return 0, nil, nil, abortedError(err)
	}
	attemptCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(attemptCtx, method, target, reader)
	if err != nil {
		return 0, nil, nil, &Error{Type: ErrTypeConnection, Title: "Requisição inválida", Detail: err.Error(), cause: err}
	}
	req.Header = headers.Clone()
	resp, err := c.httpClient.Do(req)
	if err == nil {
		defer resp.Body.Close()
		var data []byte
		data, err = io.ReadAll(resp.Body)
		if err == nil {
			return resp.StatusCode, resp.Header, data, nil
		}
	}
	switch {
	case ctx.Err() != nil:
		return 0, nil, nil, abortedError(ctx.Err())
	case attemptCtx.Err() != nil:
		return 0, nil, nil, &Error{Type: ErrTypeTimeout, Title: fmt.Sprintf("Sem resposta em %s", timeout), cause: err}
	default:
		return 0, nil, nil, &Error{Type: ErrTypeConnection, Title: "Falha de conexão com a API", Detail: redactURLError(err), cause: err}
	}
}

// redactURLError tira a URL da mensagem de *url.Error: ela não carrega a chave, mas o texto do
// erro de rede subjacente é o que interessa.
func redactURLError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err.Error()
	}
	return err.Error()
}

var pathParam = regexp.MustCompile(`\{(\w+)\}`)

func (c *Client) buildURL(template string, params map[string]string, query url.Values) (string, error) {
	var missing string
	path := pathParam.ReplaceAllStringFunc(template, func(m string) string {
		name := m[1 : len(m)-1]
		v := params[name]
		if v == "" && missing == "" {
			missing = name
		}
		return url.PathEscape(v)
	})
	if missing != "" {
		return "", fmt.Errorf("pinga: parâmetro de path ausente: %s", missing)
	}
	u := c.baseURL + path
	if qs := query.Encode(); qs != "" {
		u += "?" + qs
	}
	return u, nil
}

func decodeSuccess(status int, header http.Header, body []byte, out any) error {
	if status == http.StatusNoContent || len(bytes.TrimSpace(body)) == 0 || out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		snippet := string(body)
		if len(snippet) > maxErrorBodySnippetLen {
			snippet = snippet[:maxErrorBodySnippetLen]
		}
		return &Error{Status: status, Type: ErrTypeInvalidResponse, Title: "Resposta da API não é JSON válido", Header: header, Body: []byte(snippet), cause: err}
	}
	return nil
}

func shouldRetry(e *Error) bool {
	if e.Status == http.StatusTooManyRequests || e.Status >= 500 {
		return true
	}
	// A primeira tentativa com esta chave ainda está em andamento no servidor: esperar e repetir
	// devolve a resposta dela, sem segundo efeito.
	return e.Status == http.StatusConflict && e.Type == idempotencyInProgress
}

// backoff é exponencial com jitter: metade fixa, metade aleatória.
func backoff(attempt int) time.Duration {
	ceiling := min(float64(maxDelay), float64(baseDelay)*math.Pow(2, float64(attempt)))
	return time.Duration(ceiling/2 + mrand.Float64()*(ceiling/2))
}

var retryAfterSeconds = regexp.MustCompile(`^\d+(\.\d+)?$`)

// retryAfterTooLong é o valor devolvido para Retry-After acima do teto: maior que maxRetryAfter,
// o que faz o erro subir sem retentativa, e sempre representável em time.Duration.
const retryAfterTooLong = maxRetryAfter + time.Second

// parseRetryAfter lê Retry-After em segundos ou como data HTTP.
func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	v := strings.TrimSpace(value)
	if v == "" {
		return 0, false
	}
	if retryAfterSeconds.MatchString(v) {
		// Compara em segundos antes de converter: valor enorme estouraria time.Duration.
		secs, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsInf(secs, 0) || math.IsNaN(secs) || secs < 0 {
			return 0, false
		}
		if secs > maxRetryAfter.Seconds() {
			return retryAfterTooLong, true
		}
		return time.Duration(math.Ceil(secs*1000)) * time.Millisecond, true
	}
	t, err := http.ParseTime(v)
	if err != nil {
		return 0, false
	}
	if t.After(now.Add(maxRetryAfter)) {
		return retryAfterTooLong, true
	}
	return max(0, t.Sub(now)), true
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func abortedError(cause error) *Error {
	return &Error{Type: ErrTypeAborted, Title: "Requisição abortada", cause: cause}
}

// newUUID gera um UUID v4.
func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("pinga: crypto/rand indisponível: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
