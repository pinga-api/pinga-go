package pinga

import "context"

// WebhooksService gerencia webhooks de saída: a Pinga chama o seu endpoint a cada evento de entrega.
type WebhooksService struct{ c *Client }

// Create cria o webhook. O segredo vem em texto puro só nesta resposta: guarde-o.
func (s *WebhooksService) Create(ctx context.Context, params *CreateWebhookParams, opts ...RequestOption) (*WebhookWithSecret, error) {
	out := &WebhookWithSecret{}
	if err := s.c.request(ctx, "createWebhook", call{body: params}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// List devolve a primeira página de webhooks.
func (s *WebhooksService) List(ctx context.Context, params *ListWebhooksParams, opts ...RequestOption) (*Page[Webhook], error) {
	return paginate[Webhook](ctx, s.c, "listWebhooks", call{query: encodeQuery(params)}, opts)
}

// Get lê um webhook com as tentativas recentes.
func (s *WebhooksService) Get(ctx context.Context, id string, opts ...RequestOption) (*WebhookDetail, error) {
	out := &WebhookDetail{}
	if err := s.c.request(ctx, "getWebhook", call{path: map[string]string{"id": id}}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Update altera um webhook.
func (s *WebhooksService) Update(ctx context.Context, id string, params *UpdateWebhookParams, opts ...RequestOption) (*Webhook, error) {
	out := &Webhook{}
	if err := s.c.request(ctx, "updateWebhook", call{path: map[string]string{"id": id}, body: params}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Delete apaga um webhook.
func (s *WebhooksService) Delete(ctx context.Context, id string, opts ...RequestOption) error {
	return s.c.request(ctx, "deleteWebhook", call{path: map[string]string{"id": id}}, nil, opts)
}

// RotateSecret gera um segredo novo, que passa a valer na próxima entrega, sem janela de graça.
// Aceite os dois segredos por alguns minutos (VerifyWebhookSignature com []string{novo, antigo}).
func (s *WebhooksService) RotateSecret(ctx context.Context, id string, opts ...RequestOption) (*WebhookWithSecret, error) {
	out := &WebhookWithSecret{}
	if err := s.c.request(ctx, "rotateWebhookSecret", call{path: map[string]string{"id": id}}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Test dispara um evento `test`, assinado como os reais.
func (s *WebhooksService) Test(ctx context.Context, id string, opts ...RequestOption) (*TestWebhookResponse, error) {
	out := &TestWebhookResponse{}
	if err := s.c.request(ctx, "testWebhook", call{path: map[string]string{"id": id}}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAttempts devolve a primeira página das tentativas de um webhook.
func (s *WebhooksService) ListAttempts(ctx context.Context, id string, params *ListWebhookAttemptsParams, opts ...RequestOption) (*Page[WebhookAttempt], error) {
	return paginate[WebhookAttempt](ctx, s.c, "listWebhookAttempts", call{path: map[string]string{"id": id}, query: encodeQuery(params)}, opts)
}

// Reactivate reativa um webhook desativado por falhas seguidas.
func (s *WebhooksService) Reactivate(ctx context.Context, id string, opts ...RequestOption) (*Webhook, error) {
	out := &Webhook{}
	if err := s.c.request(ctx, "reactivateWebhook", call{path: map[string]string{"id": id}}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// ReplayFailed reenfileira as tentativas que esgotaram as retentativas.
func (s *WebhooksService) ReplayFailed(ctx context.Context, id string, params *ReplayFailedWebhookAttemptsParams, opts ...RequestOption) (*ReplayFailedWebhookAttemptsResponse, error) {
	out := &ReplayFailedWebhookAttemptsResponse{}
	if err := s.c.request(ctx, "replayFailedWebhookAttempts", call{path: map[string]string{"id": id}, query: encodeQuery(params)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// VerifySignature é um atalho para VerifyWebhookSignature. Não faz chamada à API.
func (s *WebhooksService) VerifySignature(payload []byte, signature string, secrets []string, opts ...WebhookOption) error {
	return VerifyWebhookSignature(payload, signature, secrets, opts...)
}

// ConstructEvent é um atalho para ConstructWebhookEvent. Não faz chamada à API.
func (s *WebhooksService) ConstructEvent(payload []byte, signature string, secrets []string, opts ...WebhookOption) (*WebhookEvent, error) {
	return ConstructWebhookEvent(payload, signature, secrets, opts...)
}
