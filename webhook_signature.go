package pinga

// Verificação de `X-Webhook-Signature` (`t=<unix>,v1=<hmac-sha256 hex>`).
//
// A assinatura é o HMAC-SHA256 de `{t}.{corpo bruto}` com o segredo do webhook. A comparação é
// em tempo constante (hmac.Equal).

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultWebhookTolerance é a diferença máxima padrão entre o `t` da assinatura e o relógio local.
const DefaultWebhookTolerance = 5 * time.Minute

// WebhookVerificationReason diz por que uma assinatura não confere.
type WebhookVerificationReason string

const (
	WebhookMissingSignature        WebhookVerificationReason = "missing_signature"
	WebhookMalformedSignature      WebhookVerificationReason = "malformed_signature"
	WebhookTimestampOutOfTolerance WebhookVerificationReason = "timestamp_out_of_tolerance"
	WebhookSignatureMismatch       WebhookVerificationReason = "signature_mismatch"
)

var webhookMessages = map[WebhookVerificationReason]string{
	WebhookMissingSignature:        "header X-Webhook-Signature ausente",
	WebhookMalformedSignature:      "header X-Webhook-Signature malformado: esperado t=<unix>,v1=<hex>",
	WebhookTimestampOutOfTolerance: "timestamp da assinatura fora da tolerância (possível replay)",
	WebhookSignatureMismatch:       "assinatura não confere com nenhum dos segredos",
}

// WebhookVerificationError: a assinatura não confere. Reason diz por quê; nunca carrega o segredo.
type WebhookVerificationError struct {
	Reason WebhookVerificationReason
}

func (e *WebhookVerificationError) Error() string { return "pinga: " + webhookMessages[e.Reason] }

// ErrNoWebhookSecret: nenhum segredo não vazio foi informado.
var ErrNoWebhookSecret = errors.New("pinga: nenhum segredo de webhook informado")

// WebhookOption ajusta a verificação de assinatura.
type WebhookOption func(*webhookConfig)

type webhookConfig struct {
	tolerance time.Duration
	now       func() time.Time
}

// WithTolerance troca a diferença máxima aceita entre `t` e o relógio local (padrão 5 minutos).
func WithTolerance(d time.Duration) WebhookOption {
	return func(c *webhookConfig) { c.tolerance = d }
}

// WithClock troca o relógio usado na checagem de tolerância (para testes).
func WithClock(now func() time.Time) WebhookOption {
	return func(c *webhookConfig) { c.now = now }
}

// WebhookEvent é o envelope comum a todo evento de webhook. Campos novos podem aparecer a
// qualquer momento; tipo desconhecido deve ser tratado com tolerância.
type WebhookEvent struct {
	ID         string           `json:"id"`
	Type       string           `json:"type"`
	CreatedAt  string           `json:"created_at"`
	APIVersion string           `json:"api_version,omitempty"`
	Data       WebhookEventData `json:"data"`
}

// WebhookEventData é o `data` do evento. Raw guarda o objeto inteiro, para campos que esta
// versão do SDK ainda não conhece.
type WebhookEventData struct {
	Delivery *WebhookDelivery    `json:"delivery"`
	Event    *WebhookDeliveryEvt `json:"event"`
	Raw      json.RawMessage     `json:"-"`
}

// UnmarshalJSON guarda o objeto cru além dos campos conhecidos.
func (d *WebhookEventData) UnmarshalJSON(b []byte) error {
	type alias WebhookEventData
	var a alias
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	*d = WebhookEventData(a)
	d.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// WebhookDeliveryEvt é o evento de provedor que originou o webhook.
type WebhookDeliveryEvt struct {
	ID              string            `json:"id"`
	Type            string            `json:"type"`
	OccurredAt      string            `json:"occurred_at"`
	ProviderEventID *string           `json:"provider_event_id,omitempty"`
	Data            map[string]string `json:"data,omitempty"`
	Channel         string            `json:"channel,omitempty"`
}

// WebhookDelivery é a entrega a que o evento se refere.
type WebhookDelivery struct {
	ID               string            `json:"id"`
	Status           string            `json:"status"`
	Channel          string            `json:"channel,omitempty"`
	FromAddress      *string           `json:"from_address,omitempty"`
	FromName         *string           `json:"from_name,omitempty"`
	Subject          *string           `json:"subject,omitempty"`
	Recipient        *Recipient        `json:"recipient,omitempty"`
	Template         *DeliveryTemplate `json:"template,omitempty"`
	NotificationType *struct {
		ID   string `json:"id"`
		Slug string `json:"slug"`
	} `json:"notification_type,omitempty"`
	FailureReason *string           `json:"failure_reason,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty"`
	CreatedAt     string            `json:"created_at,omitempty"`
	SentAt        *string           `json:"sent_at,omitempty"`
}

// VerifyWebhookSignature confere `X-Webhook-Signature` contra o corpo **bruto** da requisição.
// Durante uma rotação, passe o segredo novo e o antigo: a rotação não tem janela de graça no
// servidor, e aceitar os dois por alguns minutos evita perder entregas. Devolve nil quando
// confere, *WebhookVerificationError quando não.
func VerifyWebhookSignature(payload []byte, signature string, secrets []string, opts ...WebhookOption) error {
	cfg := webhookConfig{tolerance: DefaultWebhookTolerance, now: time.Now}
	for _, opt := range opts {
		opt(&cfg)
	}
	if signature == "" {
		return &WebhookVerificationError{WebhookMissingSignature}
	}
	ts, sigs, ok := parseSignatureHeader(signature)
	if !ok {
		return &WebhookVerificationError{WebhookMalformedSignature}
	}
	now := float64(cfg.now().UnixMilli()) / 1000
	if math.Abs(now-float64(ts)) > cfg.tolerance.Seconds() {
		return &WebhookVerificationError{WebhookTimestampOutOfTolerance}
	}
	var keys []string
	for _, s := range secrets {
		if s != "" {
			keys = append(keys, s)
		}
	}
	if len(keys) == 0 {
		return ErrNoWebhookSecret
	}
	prefix := strconv.FormatInt(ts, 10) + "."
	// Confere todas as combinações em vez de parar na primeira, para o tempo não depender de qual
	// segredo (ou qual `v1`) bateu.
	matched := false
	for _, key := range keys {
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(prefix))
		mac.Write(payload)
		expected := mac.Sum(nil)
		for _, sig := range sigs {
			if hmac.Equal(expected, sig) {
				matched = true
			}
		}
	}
	if !matched {
		return &WebhookVerificationError{WebhookSignatureMismatch}
	}
	return nil
}

// ConstructWebhookEvent verifica a assinatura e devolve o evento já interpretado.
func ConstructWebhookEvent(payload []byte, signature string, secrets []string, opts ...WebhookOption) (*WebhookEvent, error) {
	if err := VerifyWebhookSignature(payload, signature, secrets, opts...); err != nil {
		return nil, err
	}
	var ev WebhookEvent
	if err := json.Unmarshal(payload, &ev); err != nil {
		return nil, err
	}
	return &ev, nil
}

var (
	digitsRe = regexp.MustCompile(`^\d+$`)
	hex64Re  = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// parseSignatureHeader lê `t=<unix>,v1=<hex>[,v1=<hex>...]`. Esquemas desconhecidos (`v2=`) são
// ignorados.
func parseSignatureHeader(header string) (int64, [][]byte, bool) {
	var ts int64
	haveTS := false
	var sigs [][]byte
	for _, part := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case key == "t" && digitsRe.MatchString(value):
			n, err := strconv.ParseInt(value, 10, 64)
			if err == nil {
				ts, haveTS = n, true
			}
		case key == "v1" && hex64Re.MatchString(value):
			b, _ := hex.DecodeString(value)
			sigs = append(sigs, b)
		}
	}
	return ts, sigs, haveTS && len(sigs) > 0
}
