package pinga

import "context"

// EmailsService envia emails e valida endereços.
type EmailsService struct{ c *Client }

// Send enfileira um envio: HTML direto (HTML/Text + Subject) ou por template (Template +
// Variables). Responde 202 com o DeliveryID; acompanhe a entrega por Deliveries.Get. Sem
// WithIdempotencyKey, o SDK gera uma chave e a reaproveita nas retentativas.
func (s *EmailsService) Send(ctx context.Context, params *SendEmailParams, opts ...RequestOption) (*SendEmailResponse, error) {
	out := &SendEmailResponse{}
	if err := s.c.request(ctx, "sendEmail", call{query: encodeQuery(params), body: params}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Validate confere se um endereço pode receber email, com as mesmas regras que o envio aplica:
// sintaxe, domínio provavelmente digitado errado (com sugestão) e domínio sem MX. Use no cadastro,
// antes de gravar o endereço. Não grava nada nem envia nada, por isso não leva Idempotency-Key.
//
// Endereço recusável é resposta normal (Result EmailValidationUndeliverable), não erro. Erro é só
// requisição malformada (422, por exemplo email vazio), autenticação, escopo ou limite de taxa.
// A resposta não revela se o endereço está suprimido.
func (s *EmailsService) Validate(ctx context.Context, email string, opts ...RequestOption) (*EmailValidation, error) {
	out := &EmailValidation{}
	if err := s.c.request(ctx, "validateEmail", call{body: &ValidateEmailParams{Email: email}}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}
