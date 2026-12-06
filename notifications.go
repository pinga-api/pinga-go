package pinga

import "context"

// NotificationsService gerencia tipos de notificação: um evento do seu produto (ex.: "Cliente
// resgatou brinde") ligado a um template.
type NotificationsService struct{ c *Client }

// Create cria um tipo de notificação.
func (s *NotificationsService) Create(ctx context.Context, params *CreateNotificationTypeParams, opts ...RequestOption) (*NotificationType, error) {
	out := &NotificationType{}
	if err := s.c.request(ctx, "createNotificationType", call{body: params}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// List devolve a primeira página de tipos de notificação. Use Page.All para percorrer todas.
func (s *NotificationsService) List(ctx context.Context, params *ListNotificationTypesParams, opts ...RequestOption) (*Page[NotificationType], error) {
	return paginate[NotificationType](ctx, s.c, "listNotificationTypes", call{query: encodeQuery(params)}, opts)
}

// Get lê um tipo de notificação pelo slug.
func (s *NotificationsService) Get(ctx context.Context, slug string, opts ...RequestOption) (*NotificationType, error) {
	out := &NotificationType{}
	if err := s.c.request(ctx, "getNotificationType", call{path: map[string]string{"slug": slug}}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Update altera um tipo de notificação.
func (s *NotificationsService) Update(ctx context.Context, slug string, params *UpdateNotificationTypeParams, opts ...RequestOption) (*NotificationType, error) {
	out := &NotificationType{}
	if err := s.c.request(ctx, "updateNotificationType", call{path: map[string]string{"slug": slug}, body: params}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Delete apaga um tipo de notificação.
func (s *NotificationsService) Delete(ctx context.Context, slug string, opts ...RequestOption) error {
	return s.c.request(ctx, "deleteNotificationType", call{path: map[string]string{"slug": slug}}, nil, opts)
}

// Trigger dispara o tipo de notificação para um destinatário. Responde 202.
func (s *NotificationsService) Trigger(ctx context.Context, slug string, params *TriggerNotificationParams, opts ...RequestOption) (*TriggerNotificationResponse, error) {
	out := &TriggerNotificationResponse{}
	if err := s.c.request(ctx, "triggerNotification", call{path: map[string]string{"slug": slug}, body: params}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}
