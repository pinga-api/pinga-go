package pinga

import "context"

// DeliveriesService consulta entregas: cada envio aceito, com status e linha do tempo de eventos.
type DeliveriesService struct{ c *Client }

// List devolve a primeira página de entregas. Use Page.All para percorrer todas.
func (s *DeliveriesService) List(ctx context.Context, params *ListDeliveriesParams, opts ...RequestOption) (*Page[DeliveryListItem], error) {
	return paginate[DeliveryListItem](ctx, s.c, "listDeliveries", call{query: encodeQuery(params)}, opts)
}

// Get lê uma entrega.
func (s *DeliveriesService) Get(ctx context.Context, id string, opts ...RequestOption) (*Delivery, error) {
	out := &Delivery{}
	if err := s.c.request(ctx, "getDelivery", call{path: map[string]string{"id": id}}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Resend reenvia a entrega como uma nova, opcionalmente para outro destinatário. params pode ser nil.
func (s *DeliveriesService) Resend(ctx context.Context, id string, params *ResendDeliveryParams, opts ...RequestOption) (*ResendDeliveryResponse, error) {
	out := &ResendDeliveryResponse{}
	if err := s.c.request(ctx, "resendDelivery", call{path: map[string]string{"id": id}, body: bodyOrNil(params)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// ListWebhookAttempts devolve a primeira página das tentativas de webhook de uma entrega.
func (s *DeliveriesService) ListWebhookAttempts(ctx context.Context, id string, params *ListDeliveryWebhookAttemptsParams, opts ...RequestOption) (*Page[WebhookAttempt], error) {
	return paginate[WebhookAttempt](ctx, s.c, "listDeliveryWebhookAttempts", call{path: map[string]string{"id": id}, query: encodeQuery(params)}, opts)
}

// bodyOrNil evita mandar `null` como corpo quando o ponteiro tipado é nil.
func bodyOrNil[T any](p *T) any {
	if p == nil {
		return nil
	}
	return p
}
