package pinga

import "context"

// EmailsService envia emails.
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
