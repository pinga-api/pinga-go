package pinga

import (
	"bytes"
	"encoding/json"
	"strconv"
	"time"
)

// Tipos de request e response. Os nomes de campo no JSON são os do wire (snake_case), iguais aos
// da referência da API. Campo desconhecido na resposta é ignorado: a API pode acrescentar campo a
// qualquer momento.

// FlexInt aceita inteiro em JSON como número ou como string ("3"): o contrato declara alguns
// contadores como `integer | string`.
type FlexInt int64

// UnmarshalJSON aceita número, string numérica ou null.
func (f *FlexInt) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		if s == "" {
			return nil
		}
		b = []byte(s)
	}
	n, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil {
		return err
	}
	*f = FlexInt(n)
	return nil
}

// Object é um objeto JSON livre (variáveis, metadados, documento de template).
type Object = map[string]any

// ---- Comuns

// Recipient é um destinatário (email + nome).
type Recipient struct {
	Email string  `json:"email"`
	Name  *string `json:"name,omitempty"`
}

// Address é um endereço de email com nome opcional.
type Address struct {
	Address string  `json:"address"`
	Name    *string `json:"name,omitempty"`
}

// VariableDeclaration declara uma variável de template.
type VariableDeclaration struct {
	Name       string                `json:"name"`
	Type       string                `json:"type"`
	Required   bool                  `json:"required"`
	UISubtype  *string               `json:"ui_subtype,omitempty"`
	Example    any                   `json:"example,omitempty"`
	ItemSchema []VariableDeclaration `json:"item_schema,omitempty"`
	Fallback   *string               `json:"fallback,omitempty"`
}

// ---- Envio

// TemplateRef referencia um template por ID ou slug.
type TemplateRef struct {
	ID   string `json:"id,omitempty"`
	Slug string `json:"slug,omitempty"`
}

// SendEmailParams é o corpo do envio: por template (Template + Recipient + Variables) ou HTML
// direto (From + To + Subject + HTML/Text).
type SendEmailParams struct {
	Template  *TemplateRef      `json:"template,omitempty"`
	Recipient *Recipient        `json:"recipient,omitempty"`
	Variables Object            `json:"variables,omitempty"`
	Subject   string            `json:"subject,omitempty"`
	From      *Address          `json:"from,omitempty"`
	To        *Address          `json:"to,omitempty"`
	HTML      string            `json:"html,omitempty"`
	Text      string            `json:"text,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Category  string            `json:"category,omitempty"`

	// Test faz um envio de teste: renderiza o rascunho do template em vez da versão publicada.
	// Vai na query string (`?test=true`), não no corpo.
	Test bool `json:"-" url:"test"`
}

// SendEmailResponse é a resposta (202) do envio.
type SendEmailResponse struct {
	DeliveryID    string  `json:"delivery_id"`
	Status        string  `json:"status"`
	BlockedReason *string `json:"blocked_reason,omitempty"`
}

// ---- Validação de endereço

// Valores de EmailValidation.Result. A API pode acrescentar valores: trate o desconhecido como
// EmailValidationUnknown.
const (
	// EmailValidationDeliverable: o endereço passa nas mesmas regras que o envio aplica.
	EmailValidationDeliverable = "deliverable"
	// EmailValidationUndeliverable: o envio para este endereço seria recusado. Veja Reason.
	EmailValidationUndeliverable = "undeliverable"
	// EmailValidationUnknown: não foi possível concluir agora (por exemplo, falha temporária de
	// DNS). Não bloqueie o cadastro por isso.
	EmailValidationUnknown = "unknown"
)

// Valores de EmailValidation.Reason. A API pode acrescentar valores.
const (
	// EmailValidationReasonInvalidSyntax: o endereço não é sintaticamente válido.
	EmailValidationReasonInvalidSyntax = "invalid_syntax"
	// EmailValidationReasonLikelyTypo: o domínio parece erro de digitação; veja Suggestion.
	EmailValidationReasonLikelyTypo = "likely_typo"
	// EmailValidationReasonUndeliverableDomain: o domínio não recebe email (sem MX).
	EmailValidationReasonUndeliverableDomain = "undeliverable_domain"
)

// ValidateEmailParams é o corpo de Emails.Validate.
type ValidateEmailParams struct {
	Email string `json:"email"`
}

// EmailValidation é a resposta (200) de Emails.Validate. Endereço recusável é resposta normal,
// não erro.
type EmailValidation struct {
	Email string `json:"email"`
	// Result é um dos EmailValidation* (deliverable, undeliverable, unknown).
	Result string `json:"result"`
	// Reason explica a recusa (EmailValidationReason*); nil quando não há motivo.
	Reason *string `json:"reason"`
	// Suggestion é o endereço provavelmente pretendido, quando o domínio parece erro de
	// digitação; nil quando não há sugestão.
	Suggestion *string `json:"suggestion"`
}

// ---- Tipos de notificação

// NotificationChannel liga um canal a um template.
type NotificationChannel struct {
	Channel                       string  `json:"channel"`
	TemplateID                    string  `json:"template_id"`
	WhatsappPhoneNumberID         *string `json:"whatsapp_phone_number_id,omitempty"`
	WhatsappTemplatePublicationID *string `json:"whatsapp_template_publication_id,omitempty"`
}

// CreateNotificationTypeParams cria um tipo de notificação.
type CreateNotificationTypeParams struct {
	Slug                   string                `json:"slug"`
	Name                   string                `json:"name"`
	Description            *string               `json:"description,omitempty"`
	IsActive               *bool                 `json:"is_active,omitempty"`
	Channels               []NotificationChannel `json:"channels,omitempty"`
	NotificationCategoryID *string               `json:"notification_category_id,omitempty"`
}

// UpdateNotificationTypeParams altera um tipo de notificação. Campo nil fica como está.
type UpdateNotificationTypeParams struct {
	Name                   *string               `json:"name,omitempty"`
	Description            *string               `json:"description,omitempty"`
	IsActive               *bool                 `json:"is_active,omitempty"`
	NotificationCategoryID *string               `json:"notification_category_id,omitempty"`
	Channels               []NotificationChannel `json:"channels,omitempty"`
}

// NotificationType é um tipo de notificação.
type NotificationType struct {
	ID                     string                `json:"id"`
	Slug                   string                `json:"slug"`
	Name                   string                `json:"name"`
	Description            *string               `json:"description"`
	IsActive               bool                  `json:"is_active"`
	NotificationCategoryID string                `json:"notification_category_id"`
	Channels               []NotificationChannel `json:"channels"`
	CreatedAt              string                `json:"created_at"`
	UpdatedAt              string                `json:"updated_at"`
}

// ListNotificationTypesParams filtra a listagem de tipos de notificação.
type ListNotificationTypesParams struct {
	Cursor string `url:"cursor"`
	Limit  int    `url:"limit"`
}

// TriggerRecipient é o destinatário de um disparo.
type TriggerRecipient struct {
	Email string `json:"email,omitempty"`
	Name  string `json:"name,omitempty"`
	Phone string `json:"phone,omitempty"`
}

// TriggerNotificationParams dispara um tipo de notificação.
type TriggerNotificationParams struct {
	Recipient TriggerRecipient  `json:"recipient"`
	Variables Object            `json:"variables,omitempty"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// TriggerDeliveryResult é o resultado do disparo em um canal.
type TriggerDeliveryResult struct {
	Channel    string  `json:"channel"`
	DeliveryID *string `json:"delivery_id"`
	Status     string  `json:"status"`
	Reason     *string `json:"reason"`
}

// TriggerNotificationResponse é a resposta (202) do disparo.
type TriggerNotificationResponse struct {
	TriggerID  string                  `json:"trigger_id"`
	Deliveries []TriggerDeliveryResult `json:"deliveries"`
}

// ---- Templates

// CreateTemplateParams cria um template (já publica a versão 1).
type CreateTemplateParams struct {
	Slug        string                `json:"slug"`
	Name        string                `json:"name"`
	Description *string               `json:"description,omitempty"`
	FromAddress *string               `json:"from_address,omitempty"`
	Subject     *string               `json:"subject,omitempty"`
	Body        *string               `json:"body,omitempty"`
	TextBody    *string               `json:"text_body,omitempty"`
	Document    Object                `json:"document,omitempty"`
	Variables   []VariableDeclaration `json:"variables,omitempty"`
}

// UpdateTemplateParams grava um rascunho. Campo nil fica como está.
type UpdateTemplateParams struct {
	Name              *string               `json:"name,omitempty"`
	Description       *string               `json:"description,omitempty"`
	FromAddress       *string               `json:"from_address,omitempty"`
	Subject           *string               `json:"subject,omitempty"`
	Body              *string               `json:"body,omitempty"`
	TextBody          *string               `json:"text_body,omitempty"`
	Document          Object                `json:"document,omitempty"`
	Variables         []VariableDeclaration `json:"variables,omitempty"`
	SetActive         *bool                 `json:"set_active,omitempty"`
	ExpectedUpdatedAt *string               `json:"expected_updated_at,omitempty"`
}

// TemplateVersion é uma versão (publicada ou rascunho) de um template.
type TemplateVersion struct {
	ID                  string                `json:"id"`
	Version             FlexInt               `json:"version"`
	Status              string                `json:"status"`
	Kind                string                `json:"kind"`
	Subject             string                `json:"subject"`
	Preheader           *string               `json:"preheader"`
	Body                string                `json:"body"`
	HTMLBody            string                `json:"html_body"`
	TextBody            *string               `json:"text_body"`
	Document            Object                `json:"document"`
	Variables           []VariableDeclaration `json:"variables"`
	CreatedByAPIKeyID   *string               `json:"created_by_api_key_id"`
	IsActive            bool                  `json:"is_active"`
	ChangeSummary       *string               `json:"change_summary"`
	PublishedAt         *string               `json:"published_at"`
	PublishedByAPIKeyID *string               `json:"published_by_api_key_id"`
	RestoredFromVersion FlexInt               `json:"restored_from_version"`
	CreatedAt           string                `json:"created_at"`
}

// Template é um template com a versão ativa e o rascunho.
type Template struct {
	ID            string            `json:"id"`
	Slug          string            `json:"slug"`
	Name          string            `json:"name"`
	Description   *string           `json:"description"`
	FromAddress   *string           `json:"from_address"`
	Kind          string            `json:"kind"`
	ArchivedAt    *string           `json:"archived_at"`
	ActiveVersion *TemplateVersion  `json:"active_version"`
	HasDraft      bool              `json:"has_draft"`
	Draft         *TemplateVersion  `json:"draft"`
	Versions      []TemplateVersion `json:"versions"`
	Warnings      []any             `json:"warnings"`
	CreatedAt     string            `json:"created_at"`
	UpdatedAt     string            `json:"updated_at"`
	Channel       string            `json:"channel"`
}

// TemplateListItem é um item da listagem de templates.
type TemplateListItem struct {
	ID                  string  `json:"id"`
	Slug                string  `json:"slug"`
	Name                string  `json:"name"`
	Description         *string `json:"description"`
	FromAddress         *string `json:"from_address"`
	ActiveVersionNumber FlexInt `json:"active_version_number"`
	HasDraft            bool    `json:"has_draft"`
	ArchivedAt          *string `json:"archived_at"`
	CreatedAt           string  `json:"created_at"`
	UpdatedAt           string  `json:"updated_at"`
	Channel             string  `json:"channel"`
}

// ListTemplatesParams filtra a listagem de templates.
type ListTemplatesParams struct {
	Cursor          string `url:"cursor"`
	Limit           int    `url:"limit"`
	Search          string `url:"search"`
	IsActive        *bool  `url:"is_active"`
	Archived        *bool  `url:"archived"`
	IncludeArchived *bool  `url:"include_archived"`
}

// GetTemplateParams ajusta a leitura de um template.
type GetTemplateParams struct {
	Version         string `url:"version"`
	IncludeVersions *bool  `url:"include_versions"`
}

// ListTemplateVersionsParams pagina as versões de um template.
type ListTemplateVersionsParams struct {
	Cursor string `url:"cursor"`
	Limit  int    `url:"limit"`
}

// DeleteTemplateParams apaga um template.
type DeleteTemplateParams struct {
	Reason *string `json:"reason,omitempty"`
	// Force apaga mesmo sem arquivar antes. Não dispensa os demais bloqueios (ver
	// DeletionPreflight). Vai na query string.
	Force bool `json:"-" url:"force"`
}

// PublishTemplateParams promove o rascunho à próxima versão.
type PublishTemplateParams struct {
	ChangeSummary *string               `json:"change_summary,omitempty"`
	Variables     []VariableDeclaration `json:"variables,omitempty"`
}

// ArchiveTemplateParams arquiva um template.
type ArchiveTemplateParams struct {
	Reason *string `json:"reason,omitempty"`
}

// DeletionPreflightBlocker é um motivo que impede a exclusão.
type DeletionPreflightBlocker struct {
	Type           string  `json:"type"`
	Items          []any   `json:"items"`
	LastDeliveryAt *string `json:"last_delivery_at"`
	Count24h       FlexInt `json:"count_24h"`
	ArchivedAt     *string `json:"archived_at"`
	Message        *string `json:"message"`
}

// TemplateDeletionPreflight diz o que impede a exclusão agora.
type TemplateDeletionPreflight struct {
	Blockers           []DeletionPreflightBlocker `json:"blockers"`
	CanDelete          bool                       `json:"can_delete"`
	CanDeleteWithForce bool                       `json:"can_delete_with_force"`
}

// PreviewTemplateParams renderiza um template com variáveis de exemplo.
type PreviewTemplateParams struct {
	Variables Object `json:"variables,omitempty"`
	// Version é a versão publicada a renderizar (padrão: a ativa). Vai na query string.
	Version int `json:"-" url:"version"`
	// UseDraft renderiza o rascunho em vez de uma versão publicada. Vai na query string.
	UseDraft bool `json:"-" url:"use_draft"`
}

// PreviewTemplateResponse é o resultado da renderização.
type PreviewTemplateResponse struct {
	Subject string  `json:"subject"`
	HTML    string  `json:"html"`
	Text    *string `json:"text"`
	Version FlexInt `json:"version"`
}

// DiffTemplateVersionParams escolhe a versão de comparação.
type DiffTemplateVersionParams struct {
	Against int `url:"against"`
}

// DiffTemplateVersionResponse compara duas versões. Changes traz o diff por campo.
type DiffTemplateVersionResponse struct {
	FromVersion     FlexInt `json:"from_version"`
	ToVersion       FlexInt `json:"to_version"`
	FromPublishedAt *string `json:"from_published_at"`
	ToPublishedAt   *string `json:"to_published_at"`
	Changes         Object  `json:"changes"`
}

// RestoreTemplateVersionParams restaura uma versão antiga.
type RestoreTemplateVersionParams struct {
	ChangeSummary *string `json:"change_summary,omitempty"`
}

// RestoreWarning é um aviso da restauração.
type RestoreWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details Object `json:"details"`
}

// RestoreTemplateVersionResponse é a versão nova criada pela restauração.
type RestoreTemplateVersionResponse struct {
	Version             TemplateVersion  `json:"version"`
	RestoredFromVersion FlexInt          `json:"restored_from_version"`
	Warnings            []RestoreWarning `json:"warnings"`
}

// ExportTemplateParams ajusta a exportação.
type ExportTemplateParams struct {
	As string `url:"as"`
}

// TemplateExportSource identifica, por hash, a origem de uma exportação.
type TemplateExportSource struct {
	OrganizationIDHash     *string `json:"organization_id_hash,omitempty"`
	ExportedByAPIKeyIDHash *string `json:"exported_by_api_key_id_hash,omitempty"`
}

// TemplateExportTemplate são os metadados do template exportado.
type TemplateExportTemplate struct {
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	FromAddress *string `json:"from_address,omitempty"`
}

// TemplateExportVersionData é o conteúdo da versão exportada.
type TemplateExportVersionData struct {
	Version   FlexInt               `json:"version,omitempty"`
	Subject   string                `json:"subject"`
	MJML      string                `json:"mjml"`
	TextBody  *string               `json:"text_body,omitempty"`
	Document  Object                `json:"document,omitempty"`
	Variables []VariableDeclaration `json:"variables,omitempty"`
	Blocks    json.RawMessage       `json:"blocks,omitempty"`
}

// TemplateExport é o envelope de exportação, que Templates.Import aceita de volta.
type TemplateExport struct {
	Version     string                    `json:"version"`
	ExportedAt  string                    `json:"exported_at,omitempty"`
	Source      *TemplateExportSource     `json:"source,omitempty"`
	Template    TemplateExportTemplate    `json:"template"`
	VersionData TemplateExportVersionData `json:"version_data"`
}

// ImportTemplateOptions renomeia o template importado (query string).
type ImportTemplateOptions struct {
	Slug string `url:"slug"`
	Name string `url:"name"`
}

// ImportTemplateResponse é o template criado pela importação.
type ImportTemplateResponse struct {
	Template Template `json:"template"`
	Warnings []string `json:"warnings"`
}

// ---- Entregas

// DeliveryTemplate é o template usado numa entrega.
type DeliveryTemplate struct {
	ID      string  `json:"id"`
	Slug    string  `json:"slug"`
	Version FlexInt `json:"version"`
}

// DeliveryEvent é um evento na linha do tempo de uma entrega.
type DeliveryEvent struct {
	Type       string  `json:"type"`
	OccurredAt string  `json:"occurred_at"`
	Payload    Object  `json:"payload"`
	Channel    string  `json:"channel"`
	Provider   *string `json:"provider"`
}

// DeliveryNotificationType é o tipo de notificação que gerou a entrega.
type DeliveryNotificationType struct {
	Slug      string  `json:"slug"`
	TriggerID *string `json:"trigger_id,omitempty"`
}

// DeliveryListItem é um item da listagem de entregas.
type DeliveryListItem struct {
	ID               string                    `json:"id"`
	Mode             string                    `json:"mode"`
	DeliveryMode     string                    `json:"delivery_mode"`
	Status           string                    `json:"status"`
	Recipient        Recipient                 `json:"recipient"`
	Template         *DeliveryTemplate         `json:"template"`
	NotificationType *DeliveryNotificationType `json:"notification_type"`
	Subject          string                    `json:"subject"`
	CreatedAt        string                    `json:"created_at"`
	SentAt           *string                   `json:"sent_at"`
	DeliveredAt      *string                   `json:"delivered_at"`
	BouncedAt        *string                   `json:"bounced_at"`
	OpenedAt         *string                   `json:"opened_at"`
	ClickedAt        *string                   `json:"clicked_at"`
	Channel          string                    `json:"channel"`
	Provider         *string                   `json:"provider"`
	Sender           *string                   `json:"sender"`
}

// Delivery é o detalhe de uma entrega, com a linha do tempo de eventos.
type Delivery struct {
	DeliveryListItem
	From               Address         `json:"from"`
	RenderedHTML       string          `json:"rendered_html"`
	RenderedText       *string         `json:"rendered_text"`
	Metadata           Object          `json:"metadata"`
	Variables          Object          `json:"variables"`
	Events             []DeliveryEvent `json:"events"`
	ResendOfDeliveryID *string         `json:"resend_of_delivery_id"`
	Resends            []string        `json:"resends"`
	StartedAt          *string         `json:"started_at"`
	FailedAt           *string         `json:"failed_at"`
	FailureReason      *string         `json:"failure_reason"`
}

// ListDeliveriesParams filtra a listagem de entregas.
type ListDeliveriesParams struct {
	Status                 string    `url:"status"`
	Mode                   string    `url:"mode"`
	Channel                string    `url:"channel"`
	TemplateID             string    `url:"template_id"`
	NotificationTypeSlug   string    `url:"notification_type_slug"`
	RecipientEmail         string    `url:"recipient_email"`
	RecipientEmailContains string    `url:"recipient_email_contains"`
	Q                      string    `url:"q"`
	CreatedAfter           time.Time `url:"created_after"`
	CreatedBefore          time.Time `url:"created_before"`
	Cursor                 string    `url:"cursor"`
	Limit                  int       `url:"limit"`
}

// ResendDeliveryParams reenvia uma entrega, opcionalmente para outro destinatário.
type ResendDeliveryParams struct {
	OverrideRecipient *Recipient `json:"override_recipient,omitempty"`
	Reason            *string    `json:"reason,omitempty"`
}

// ResendDeliveryResponse é a entrega nova criada pelo reenvio.
type ResendDeliveryResponse struct {
	DeliveryID         string  `json:"delivery_id"`
	OriginalDeliveryID string  `json:"original_delivery_id"`
	Status             string  `json:"status"`
	BlockedReason      *string `json:"blocked_reason"`
}

// ListDeliveryWebhookAttemptsParams filtra as tentativas de webhook de uma entrega.
type ListDeliveryWebhookAttemptsParams struct {
	EventID   string `url:"event_id"`
	EventType string `url:"event_type"`
	Status    string `url:"status"`
	Cursor    string `url:"cursor"`
	Limit     int    `url:"limit"`
}

// ---- Webhooks

// CreateWebhookParams cria um webhook.
type CreateWebhookParams struct {
	URL         string   `json:"url"`
	Events      []string `json:"events"`
	Description *string  `json:"description,omitempty"`
}

// UpdateWebhookParams altera um webhook. Campo nil fica como está.
type UpdateWebhookParams struct {
	URL         *string  `json:"url,omitempty"`
	Events      []string `json:"events,omitempty"`
	IsActive    *bool    `json:"is_active,omitempty"`
	Description *string  `json:"description,omitempty"`
}

// Webhook é um webhook de saída.
type Webhook struct {
	ID                  string   `json:"id"`
	URL                 string   `json:"url"`
	Events              []string `json:"events"`
	Status              string   `json:"status"`
	SecretPrefix        string   `json:"secret_prefix"`
	ConsecutiveFailures FlexInt  `json:"consecutive_failures"`
	LastSuccessAt       *string  `json:"last_success_at"`
	LastFailureAt       *string  `json:"last_failure_at"`
	AutoDisabledAt      *string  `json:"auto_disabled_at"`
	AutoDisabledReason  *string  `json:"auto_disabled_reason"`
	Description         *string  `json:"description"`
	CreatedAt           string   `json:"created_at"`
	UpdatedAt           string   `json:"updated_at"`
}

// WebhookWithSecret é a resposta da criação e da rotação: a única vez em que o segredo vem em
// texto puro.
type WebhookWithSecret struct {
	Webhook Webhook `json:"webhook"`
	Secret  string  `json:"secret"`
}

// WebhookAttempt é uma tentativa de entrega de webhook.
type WebhookAttempt struct {
	ID                string         `json:"id"`
	CustomerWebhookID string         `json:"customer_webhook_id"`
	EventID           *string        `json:"event_id"`
	EventType         string         `json:"event_type"`
	AttemptNumber     FlexInt        `json:"attempt_number"`
	StatusCode        FlexInt        `json:"status_code"`
	ResponseBody      *string        `json:"response_body"`
	ResponseHeaders   map[string]any `json:"response_headers"`
	LatencyMS         FlexInt        `json:"latency_ms"`
	Error             *string        `json:"error"`
	Succeeded         bool           `json:"succeeded"`
	AttemptedAt       string         `json:"attempted_at"`
}

// WebhookDetail é um webhook com as tentativas recentes.
type WebhookDetail struct {
	Webhook        Webhook          `json:"webhook"`
	RecentAttempts []WebhookAttempt `json:"recent_attempts"`
}

// ListWebhooksParams filtra a listagem de webhooks.
type ListWebhooksParams struct {
	Status string `url:"status"`
	Cursor string `url:"cursor"`
	Limit  int    `url:"limit"`
}

// ListWebhookAttemptsParams filtra as tentativas de um webhook.
type ListWebhookAttemptsParams struct {
	EventID string `url:"event_id"`
	Status  string `url:"status"`
	Cursor  string `url:"cursor"`
	Limit   int    `url:"limit"`
}

// TestWebhookResponse é a resposta do disparo de teste.
type TestWebhookResponse struct {
	Message string `json:"message"`
}

// ReplayFailedWebhookAttemptsParams escolhe a janela de tentativas a reenfileirar.
type ReplayFailedWebhookAttemptsParams struct {
	Since time.Time `url:"since"`
	Until time.Time `url:"until"`
	Max   int       `url:"max"`
}

// ReplayFailedWebhookAttemptsResponse diz quantas tentativas voltaram para a fila.
type ReplayFailedWebhookAttemptsResponse struct {
	Replayed FlexInt `json:"replayed"`
	Limit    FlexInt `json:"limit"`
}

// ---- Supressões

// CreateSuppressionParams suprime um endereço.
type CreateSuppressionParams struct {
	Email  string `json:"email"`
	Reason string `json:"reason"`
}

// Suppression é um endereço suprimido.
type Suppression struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Reason    string `json:"reason"`
	Source    string `json:"source"`
	CreatedAt string `json:"created_at"`
}

// ListSuppressionsParams filtra a listagem de supressões.
type ListSuppressionsParams struct {
	Reason string `url:"reason"`
	Source string `url:"source"`
	Search string `url:"search"`
	Cursor string `url:"cursor"`
	Limit  int    `url:"limit"`
}
