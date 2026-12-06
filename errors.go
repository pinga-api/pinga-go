package pinga

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

// Valores de Error.Type para erros que nascem no próprio SDK, sem resposta HTTP (Status 0). Os
// erros que a API devolve trazem o `type` do Problem Details, uma URI como
// `https://pinga.api.br/errors/validation`.
const (
	// ErrTypeConnection: falha de rede (DNS, conexão recusada, TLS).
	ErrTypeConnection = "connection_error"
	// ErrTypeTimeout: a tentativa passou do timeout configurado.
	ErrTypeTimeout = "timeout"
	// ErrTypeAborted: o context.Context da chamada foi cancelado ou venceu.
	ErrTypeAborted = "aborted"
	// ErrTypeInvalidResponse: resposta 2xx com corpo que não é JSON válido.
	ErrTypeInvalidResponse = "invalid_response"
)

// VariableError é um item de `variable_errors`: variável de template ausente ou inválida.
type VariableError struct {
	Field   string `json:"field,omitempty"`
	Name    string `json:"name,omitempty"`
	Code    string `json:"code,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// RenderError é um item de `errors` quando a falha é de renderização de template.
type RenderError struct {
	Stage   string `json:"stage"`
	Line    *int   `json:"line"`
	Column  *int   `json:"column"`
	Message string `json:"message"`
}

// Error é o erro de toda chamada do SDK. Recupere com errors.As:
//
//	var perr *pinga.Error
//	if errors.As(err, &perr) && perr.Type == "https://pinga.api.br/errors/validation" { ... }
//
// Para lógica de programa, use Type: é a URI estável do Problem Details (RFC 9457) e não muda
// entre versões. Title e Detail são texto para humanos. A API key nunca aparece na mensagem.
type Error struct {
	// Status HTTP. 0 quando o erro nasceu no SDK, sem resposta (ver ErrType*).
	Status int
	// URI estável do tipo do erro, ou um valor ErrType*.
	Type     string
	Title    string
	Detail   string
	Instance string
	// TraceID identifica o trace da requisição. Mande junto ao pedir suporte.
	TraceID string
	// Code é o código legível por máquina presente em alguns erros (`error`).
	Code string
	// Errors é o `errors` cru do Problem Details: mapa campo → mensagens na validação (ver
	// FieldErrors) ou lista com etapa, linha e coluna na renderização (ver RenderErrors).
	Errors         json.RawMessage
	VariableErrors []VariableError
	Header         http.Header
	// Body é o corpo da resposta (até 500 bytes quando não é JSON).
	Body  []byte
	cause error
}

func (e *Error) Error() string {
	head := e.Type
	if e.Title != "" {
		head = e.Title
	}
	if e.Status > 0 {
		head = fmt.Sprintf("%d %s", e.Status, head)
	}
	if e.Detail != "" {
		head += ": " + e.Detail
	}
	return "pinga: " + head
}

// Unwrap devolve a causa (erro de rede, context.Canceled, context.DeadlineExceeded...).
func (e *Error) Unwrap() error { return e.cause }

// FieldErrors devolve `errors` como mapa campo → mensagens, quando é esse o formato.
func (e *Error) FieldErrors() map[string][]string {
	var m map[string][]string
	if len(e.Errors) == 0 || json.Unmarshal(e.Errors, &m) != nil {
		return nil
	}
	return m
}

// RenderErrors devolve `errors` como lista de erros de renderização, quando é esse o formato.
func (e *Error) RenderErrors() []RenderError {
	var l []RenderError
	if len(e.Errors) == 0 || json.Unmarshal(e.Errors, &l) != nil {
		return nil
	}
	return l
}

type problemDetails struct {
	Type           *string         `json:"type"`
	Title          *string         `json:"title"`
	Detail         *string         `json:"detail"`
	Instance       *string         `json:"instance"`
	TraceID        *string         `json:"trace_id"`
	Error          *string         `json:"error"`
	Errors         json.RawMessage `json:"errors"`
	VariableErrors []VariableError `json:"variable_errors"`
}

func errorFromResponse(status int, header http.Header, body []byte) *Error {
	e := &Error{Status: status, Type: "about:blank", Header: header}
	var p problemDetails
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '{' && json.Unmarshal(trimmed, &p) == nil {
		e.Type = orDefault(p.Type, e.Type)
		e.Title = orDefault(p.Title, "")
		e.Detail = orDefault(p.Detail, "")
		e.Instance = orDefault(p.Instance, "")
		e.TraceID = orDefault(p.TraceID, "")
		e.Code = orDefault(p.Error, "")
		if len(p.Errors) > 0 && string(p.Errors) != "null" {
			e.Errors = p.Errors
		}
		e.VariableErrors = p.VariableErrors
		e.Body = body
	} else {
		snippet := body
		if len(snippet) > maxErrorBodySnippetLen {
			snippet = snippet[:maxErrorBodySnippetLen]
		}
		e.Detail = string(snippet)
		e.Body = snippet
	}
	if e.Title == "" {
		e.Title = http.StatusText(status)
	}
	return e
}

func orDefault(v *string, d string) string {
	if v == nil || *v == "" {
		return d
	}
	return *v
}
