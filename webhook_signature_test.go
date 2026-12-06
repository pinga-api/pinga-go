package pinga

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	whSecret = "whsec_novo"
	whOld    = "whsec_antigo"
)

var (
	whNow     = time.Unix(1_765_000_000, 0)
	whPayload = []byte(`{"id":"evt_1","type":"email.delivered","created_at":"2026-12-05T12:00:00Z","data":{"delivery":{"id":"d_1","status":"delivered"},"novo":1}}`)
)

func sign(secret string, ts int64, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", ts)
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func header(secret string, ts int64, payload []byte) string {
	return fmt.Sprintf("t=%d,v1=%s", ts, sign(secret, ts, payload))
}

func clock(t time.Time) WebhookOption { return WithClock(func() time.Time { return t }) }

func reason(err error) WebhookVerificationReason {
	var ve *WebhookVerificationError
	if errors.As(err, &ve) {
		return ve.Reason
	}
	return ""
}

func TestWebhookValidSignature(t *testing.T) {
	h := header(whSecret, whNow.Unix(), whPayload)
	if err := VerifyWebhookSignature(whPayload, h, []string{whSecret}, clock(whNow)); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookRejectsTamperedBody(t *testing.T) {
	h := header(whSecret, whNow.Unix(), whPayload)
	tampered := []byte(strings.Replace(string(whPayload), "delivered", "bounced", 1))
	if r := reason(VerifyWebhookSignature(tampered, h, []string{whSecret}, clock(whNow))); r != WebhookSignatureMismatch {
		t.Errorf("reason = %q", r)
	}
}

func TestWebhookRejectsWrongSecret(t *testing.T) {
	h := header("whsec_outro", whNow.Unix(), whPayload)
	err := VerifyWebhookSignature(whPayload, h, []string{whSecret}, clock(whNow))
	if reason(err) != WebhookSignatureMismatch || strings.Contains(err.Error(), whSecret) {
		t.Errorf("err = %v", err)
	}
}

func TestWebhookAcceptsAnySecretDuringRotation(t *testing.T) {
	h := header(whOld, whNow.Unix(), whPayload)
	if err := VerifyWebhookSignature(whPayload, h, []string{whSecret, whOld}, clock(whNow)); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookMultipleV1AndUnknownSchemes(t *testing.T) {
	ts := whNow.Unix()
	h := fmt.Sprintf("t=%d, v2=abc, v1=%s, v1=%s", ts, strings.Repeat("0", 64), sign(whSecret, ts, whPayload))
	if err := VerifyWebhookSignature(whPayload, h, []string{whSecret}, clock(whNow)); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookTolerance(t *testing.T) {
	ts := whNow.Unix()
	h := header(whSecret, ts, whPayload)
	for _, d := range []time.Duration{5 * time.Minute, -5 * time.Minute} {
		if err := VerifyWebhookSignature(whPayload, h, []string{whSecret}, clock(whNow.Add(d))); err != nil {
			t.Errorf("%v: %v", d, err)
		}
	}
	for _, d := range []time.Duration{5*time.Minute + time.Second, -5*time.Minute - time.Second} {
		if r := reason(VerifyWebhookSignature(whPayload, h, []string{whSecret}, clock(whNow.Add(d)))); r != WebhookTimestampOutOfTolerance {
			t.Errorf("%v: reason = %q", d, r)
		}
	}
	if err := VerifyWebhookSignature(whPayload, h, []string{whSecret}, clock(whNow.Add(time.Hour)), WithTolerance(2*time.Hour)); err != nil {
		t.Errorf("tolerância customizada: %v", err)
	}
}

func TestWebhookMissingAndMalformed(t *testing.T) {
	if r := reason(VerifyWebhookSignature(whPayload, "", []string{whSecret})); r != WebhookMissingSignature {
		t.Errorf("reason = %q", r)
	}
	for _, h := range []string{"lixo", "t=abc,v1=" + strings.Repeat("a", 64), fmt.Sprintf("t=%d", whNow.Unix()), fmt.Sprintf("t=%d,v1=curto", whNow.Unix())} {
		if r := reason(VerifyWebhookSignature(whPayload, h, []string{whSecret}, clock(whNow))); r != WebhookMalformedSignature {
			t.Errorf("%q: reason = %q", h, r)
		}
	}
}

func TestConstructWebhookEvent(t *testing.T) {
	h := header(whSecret, whNow.Unix(), whPayload)
	ev, err := ConstructWebhookEvent(whPayload, h, []string{whSecret}, clock(whNow))
	if err != nil {
		t.Fatal(err)
	}
	if ev.ID != "evt_1" || ev.Type != "email.delivered" || ev.Data.Delivery == nil || ev.Data.Delivery.ID != "d_1" {
		t.Errorf("evento = %+v", ev)
	}
	if !strings.Contains(string(ev.Data.Raw), `"novo":1`) {
		t.Errorf("Raw = %s", ev.Data.Raw)
	}
	if _, err := ConstructWebhookEvent(whPayload, h, []string{"whsec_x"}, clock(whNow)); reason(err) != WebhookSignatureMismatch {
		t.Errorf("err = %v", err)
	}
}

func TestWebhookRequiresSecret(t *testing.T) {
	h := header(whSecret, whNow.Unix(), whPayload)
	for _, s := range [][]string{nil, {}, {""}} {
		if err := VerifyWebhookSignature(whPayload, h, s, clock(whNow)); !errors.Is(err, ErrNoWebhookSecret) {
			t.Errorf("%v: err = %v", s, err)
		}
	}
}

func TestWebhookAvailableOnClient(t *testing.T) {
	c, err := NewClient(WithAPIKey("k"))
	if err != nil {
		t.Fatal(err)
	}
	h := header(whSecret, whNow.Unix(), whPayload)
	if err := c.Webhooks.VerifySignature(whPayload, h, []string{whSecret}, clock(whNow)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Webhooks.ConstructEvent(whPayload, h, []string{whSecret}, clock(whNow)); err != nil {
		t.Fatal(err)
	}
}
