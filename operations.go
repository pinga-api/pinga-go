package pinga

// Registro das operações do contrato que o SDK cobre, pelo `operationId` do openapi-public.json.
//
// Todo método de recurso chama `request(ctx, "<operationId>", ...)` ou
// `paginate[T](ctx, s.c, "<operationId>", ...)` com uma chave daqui. O gate de cobertura
// (cmd/check-coverage) confere método, path e `Idempotency-Key` de cada entrada contra o
// contrato, e confere que cada entrada é usada por algum método.

// OperationSpec descreve uma operação do contrato.
type OperationSpec struct {
	Method string
	// Path do contrato, com `{param}` no lugar dos parâmetros.
	Path string
	// A operação aceita `Idempotency-Key`. O SDK manda a chave (a do chamador, ou uma gerada) e,
	// por isso, pode retentar a escrita com segurança.
	Idempotent bool
}

// Operations é o registro único de operações cobertas pelo SDK.
var Operations = map[string]OperationSpec{
	// Envio
	"sendEmail":     {"POST", "/v1/emails", true},
	"validateEmail": {"POST", "/v1/emails/validate", false},

	// Tipos de notificação
	"createNotificationType": {"POST", "/v1/notifications", true},
	"listNotificationTypes":  {"GET", "/v1/notifications", false},
	"getNotificationType":    {"GET", "/v1/notifications/{slug}", false},
	"updateNotificationType": {"PUT", "/v1/notifications/{slug}", true},
	"deleteNotificationType": {"DELETE", "/v1/notifications/{slug}", false},
	"triggerNotification":    {"POST", "/v1/notifications/{slug}/trigger", true},

	// Templates
	"createTemplate":               {"POST", "/v1/templates", true},
	"listTemplates":                {"GET", "/v1/templates", false},
	"getTemplate":                  {"GET", "/v1/templates/{id}", false},
	"updateTemplate":               {"PUT", "/v1/templates/{id}", true},
	"deleteTemplate":               {"DELETE", "/v1/templates/{id}", false},
	"getTemplateBySlug":            {"GET", "/v1/templates/by-slug/{slug}", false},
	"listTemplateVersions":         {"GET", "/v1/templates/{id}/versions", false},
	"publishTemplate":              {"POST", "/v1/templates/{id}/publish", true},
	"discardTemplateDraft":         {"DELETE", "/v1/templates/{id}/draft", false},
	"archiveTemplate":              {"POST", "/v1/templates/{id}/archive", false},
	"unarchiveTemplate":            {"POST", "/v1/templates/{id}/unarchive", false},
	"getTemplateDeletionPreflight": {"GET", "/v1/templates/{id}/deletion-preflight", false},
	"previewTemplate":              {"POST", "/v1/templates/{id}/preview", false},
	"diffTemplateVersion":          {"GET", "/v1/templates/{id}/versions/{n}/diff", false},
	"restoreTemplateVersion":       {"POST", "/v1/templates/{id}/versions/{n}/restore", true},
	"exportTemplate":               {"GET", "/v1/templates/{id}/export", false},
	"exportTemplateVersion":        {"GET", "/v1/templates/{id}/versions/{n}/export", false},
	"importTemplate":               {"POST", "/v1/templates/import", true},

	// Entregas
	"listDeliveries":              {"GET", "/v1/deliveries", false},
	"getDelivery":                 {"GET", "/v1/deliveries/{id}", false},
	"resendDelivery":              {"POST", "/v1/deliveries/{id}/resend", true},
	"listDeliveryWebhookAttempts": {"GET", "/v1/deliveries/{id}/webhook-attempts", false},

	// Webhooks
	"createWebhook":               {"POST", "/v1/webhooks", false},
	"listWebhooks":                {"GET", "/v1/webhooks", false},
	"getWebhook":                  {"GET", "/v1/webhooks/{id}", false},
	"updateWebhook":               {"PUT", "/v1/webhooks/{id}", false},
	"deleteWebhook":               {"DELETE", "/v1/webhooks/{id}", false},
	"rotateWebhookSecret":         {"POST", "/v1/webhooks/{id}/rotate-secret", false},
	"testWebhook":                 {"POST", "/v1/webhooks/{id}/test", false},
	"listWebhookAttempts":         {"GET", "/v1/webhooks/{id}/attempts", false},
	"reactivateWebhook":           {"POST", "/v1/webhooks/{id}/reactivate", false},
	"replayFailedWebhookAttempts": {"POST", "/v1/webhooks/{id}/replay-failed", false},

	// Supressões
	"createSuppression": {"POST", "/v1/suppressions", false},
	"listSuppressions":  {"GET", "/v1/suppressions", false},
	"deleteSuppression": {"DELETE", "/v1/suppressions/{email}", false},
}
