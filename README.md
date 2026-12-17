# pinga-go

SDK oficial em Go da [Pinga](https://pinga.api.br), API de email transacional.

- **Go 1.24+**, só biblioteca padrão: nenhuma dependência.
- `context.Context` como primeiro parâmetro de toda chamada.
- Idempotência, retentativa, paginação, erro tipado (`errors.As`) e verificação de webhook já resolvidos.
- Escrito à mão, com paridade de comportamento com o [SDK TypeScript](https://github.com/pinga-api/pinga-node).

> Versão `0.x`: a superfície pode mudar entre versões menores até o contrato da API estabilizar.

## Instalação

```bash
go get github.com/pinga-api/pinga-go
```

## Primeiro envio

Você precisa de uma API key (painel → **Configurações → API keys**), de um domínio remetente
verificado e de um template publicado. O [início rápido](https://docs.pinga.api.br/inicio-rapido)
cobre os três passos.

```bash
export PINGA_API_KEY="pg_live_..."
```

```go
package main

import (
	"context"
	"fmt"
	"log"

	pinga "github.com/pinga-api/pinga-go"
)

func main() {
	client, err := pinga.NewClient() // lê PINGA_API_KEY do ambiente
	if err != nil {
		log.Fatal(err)
	}

	res, err := client.Emails.Send(context.Background(), &pinga.SendEmailParams{
		Template:  &pinga.TemplateRef{Slug: "resgate_de_brinde"},
		Recipient: &pinga.Recipient{Email: "ana@exemplo.com.br", Name: pinga.String("Ana")},
		Variables: pinga.Object{"nome": "Ana", "brinde": "camiseta tamanho M"},
		Category:  "transactional",
	}, pinga.WithIdempotencyKey("pedido-8412-brinde"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(res.DeliveryID, res.Status)
}
```

O envio é assíncrono: a resposta (`202`) diz que a Pinga aceitou o trabalho, não que o email chegou.
O mesmo programa está em [`examples/first-send`](examples/first-send/main.go).

Envio com HTML direto, sem template:

```go
package main

import (
	"context"
	"fmt"
	"log"

	pinga "github.com/pinga-api/pinga-go"
)

func main() {
	client, err := pinga.NewClient()
	if err != nil {
		log.Fatal(err)
	}

	res, err := client.Emails.Send(context.Background(), &pinga.SendEmailParams{
		From:     &pinga.Address{Address: "no-reply@suaempresa.com.br", Name: pinga.String("Sua Empresa")},
		To:       &pinga.Address{Address: "ana@exemplo.com.br"},
		Subject:  "Seu recibo",
		HTML:     "<p>Obrigado pela compra.</p>",
		Category: "transactional",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(res.DeliveryID, res.Status)
}
```

## Recursos

| Recurso | Métodos |
|---|---|
| `client.Emails` | `Send`, `Validate` |
| `client.Notifications` | `Create`, `List`, `Get`, `Update`, `Delete`, `Trigger` |
| `client.Templates` | `Create`, `List`, `Get`, `GetBySlug`, `Update`, `Delete`, `DeletionPreflight`, `ListVersions`, `Publish`, `DiscardDraft`, `Archive`, `Unarchive`, `Preview`, `DiffVersion`, `RestoreVersion`, `Export`, `ExportVersion`, `Import` |
| `client.Deliveries` | `List`, `Get`, `Resend`, `ListWebhookAttempts` |
| `client.Webhooks` | `Create`, `List`, `Get`, `Update`, `Delete`, `RotateSecret`, `Test`, `ListAttempts`, `Reactivate`, `ReplayFailed`, `VerifySignature`, `ConstructEvent` |
| `client.Suppressions` | `Create`, `List`, `Delete` |

São as 43 operações do núcleo transacional. Os campos JSON são os do wire, em `snake_case`, iguais
aos da [referência da API](https://docs.pinga.api.br/referencia/envio/emails/post). Campo opcional
de request é ponteiro; use `pinga.String`, `pinga.Bool` e `pinga.Int`. Campanhas, listas de
contatos, segmentos e domínios remetentes entram numa versão seguinte.

```go
// Dispara um tipo de notificação
_, err = client.Notifications.Trigger(ctx, "resgate_de_brinde", &pinga.TriggerNotificationParams{
	Recipient: pinga.TriggerRecipient{Email: "ana@exemplo.com.br", Name: "Ana"},
	Variables: pinga.Object{"nome": "Ana", "brinde": "camiseta tamanho M"},
})

// Template: Update grava rascunho, Publish promove à próxima versão
_, err = client.Templates.Update(ctx, templateID, &pinga.UpdateTemplateParams{Subject: pinga.String("Seu brinde chegou, {{ nome }}")})
_, err = client.Templates.Publish(ctx, templateID, &pinga.PublishTemplateParams{ChangeSummary: pinga.String("novo assunto")})

// Status de uma entrega
delivery, err := client.Deliveries.Get(ctx, res.DeliveryID)
```

## Validação de endereço no cadastro

`Emails.Validate` confere um endereço com as mesmas regras que o envio aplica, sem enviar nem gravar
nada. Use no formulário de cadastro, antes de salvar o email:

```go
v, err := client.Emails.Validate(ctx, "ana@gmial.com")
if err != nil {
	return err // 422 (email vazio), autenticação, escopo ou limite de taxa
}
switch v.Result {
case pinga.EmailValidationUndeliverable:
	if v.Suggestion != nil {
		return fmt.Errorf("você quis dizer %s?", *v.Suggestion)
	}
	return errors.New("este email não pode receber mensagens")
default:
	// deliverable, unknown (falha temporária) ou valor novo da API: aceite o cadastro
}
```

- endereço recusável é resposta normal, não erro: `Result` é `undeliverable` e `Reason` diz o
  motivo (`invalid_syntax`, `likely_typo` ou `undeliverable_domain`);
- `unknown` quer dizer que não deu para concluir agora; não bloqueie o cadastro por isso;
- a resposta não revela se o endereço está suprimido;
- a chamada não leva `Idempotency-Key` e, como toda escrita sem chave, não é retentada pelo SDK.
  Uma chave de escopo `send` basta.

## Paginação

Toda listagem devolve a primeira página (`*pinga.Page[T]`). `Page.All(ctx)` é um iterador
(`iter.Seq2[T, error]`) que percorre todos os itens e busca as páginas seguintes por `next_cursor`,
sob demanda:

```go
page, err := client.Deliveries.List(ctx, &pinga.ListDeliveriesParams{Status: "bounced", Limit: 100})
if err != nil {
	return err
}
for delivery, err := range page.All(ctx) {
	if err != nil {
		return err
	}
	fmt.Println(delivery.ID)
}

// Controle manual
for page.HasNextPage() {
	page, err = page.NextPage(ctx)
	if err != nil {
		return err
	}
}
```

O cursor é opaco: guarde e reenvie `NextCursor` como está (`ListDeliveriesParams{Cursor: ...}`).

## Webhooks

Verifique a assinatura com o **corpo bruto** da requisição, antes de interpretar o JSON:

```go
http.HandleFunc("/webhooks/pinga", func(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	event, err := pinga.ConstructWebhookEvent(body, r.Header.Get("X-Webhook-Signature"),
		[]string{os.Getenv("PINGA_WEBHOOK_SECRET")})
	if err != nil {
		var verr *pinga.WebhookVerificationError
		if errors.As(err, &verr) {
			http.Error(w, "", http.StatusBadRequest)
			return
		}
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	if event.Type == "email.bounced" {
		// ...
	}
	w.WriteHeader(http.StatusNoContent)
})
```

- a comparação é em tempo constante (`hmac.Equal`);
- assinatura com mais de 5 minutos de diferença do relógio local é recusada (`pinga.WithTolerance` muda);
- durante a rotação do segredo, passe os dois: `[]string{novo, antigo}`. A rotação vale na entrega
  seguinte, sem janela de graça no servidor;
- `pinga.VerifyWebhookSignature(...)` só verifica e devolve `nil` ou o erro, sem interpretar o JSON.

## Configuração

```go
client, err := pinga.NewClient(
	pinga.WithAPIKey("pg_live_..."),              // padrão: PINGA_API_KEY
	pinga.WithBaseURL("https://api.pinga.api.br"), // padrão; ou PINGA_BASE_URL
	pinga.WithMaxRetries(2),                       // retentativas automáticas por chamada
	pinga.WithTimeout(30*time.Second),             // por tentativa
	pinga.WithHTTPClient(&http.Client{}),          // transporte próprio, se precisar
)
```

Toda chamada aceita opções no fim: `pinga.WithIdempotencyKey`, `pinga.WithRequestMaxRetries`,
`pinga.WithRequestTimeout` e `pinga.WithHeader`. Cancelamento e prazo total vêm do `ctx`.

## Idempotência

As operações que a API protege com `Idempotency-Key` (envio, criação de template, publicação e
outras) sempre saem com uma chave:

- passe `pinga.WithIdempotencyKey` para usar a sua. É o recomendado: uma chave derivada do seu
  domínio (`pedido-8412-recibo`) protege também contra o seu próprio processo reenviar;
- sem ela, o SDK gera uma por chamada e **reaproveita a mesma em todas as retentativas**. Uma
  retentativa automática nunca vira um segundo email.

Passar chave numa operação que não a aceita é erro, antes de qualquer requisição.

## Retentativas

O SDK retenta sozinho, até `WithMaxRetries` vezes:

- `429`, respeitando o `Retry-After` (em segundos ou data HTTP; acima de 60 s o erro sobe);
- `5xx`, timeout e falha de rede, com backoff exponencial e jitter;
- `409` de "requisição com esta chave em andamento".

Só operação idempotente é retentada: `GET`, ou escrita que leva `Idempotency-Key`. Uma escrita sem
chave falha na primeira tentativa, e a decisão de repetir fica com você. Cancelar o `ctx` nunca é
retentado.

## Erros

Toda falha de chamada é um `*pinga.Error`, compatível com `errors.As`. A API responde erros em
[Problem Details](https://docs.pinga.api.br/convencoes), e o SDK expõe os campos:

```go
_, err := client.Emails.Send(ctx, params)
var perr *pinga.Error
if errors.As(err, &perr) {
	perr.Type           // URI estável, ex.: "https://pinga.api.br/errors/validation" — use este para lógica
	perr.Status         // 422
	perr.Title          // texto para humanos
	perr.Detail
	perr.TraceID        // mande junto ao pedir suporte
	perr.FieldErrors()  // validação: campo → mensagens
	perr.RenderErrors() // renderização de template: etapa, linha, coluna
	perr.VariableErrors // variáveis de template ausentes ou inválidas
}
```

Erros que nascem no SDK, sem resposta da API, têm `Status` `0` e `Type` em
`pinga.ErrTypeConnection`, `ErrTypeTimeout`, `ErrTypeAborted` (o `ctx` foi cancelado ou venceu;
`errors.Is(err, context.Canceled)` funciona) e `ErrTypeInvalidResponse`.

A API key nunca aparece em mensagem de erro, nem ao formatar o cliente (`fmt.Printf("%+v", client)`
imprime `[REDACTED]`). `NewClient` recusa chave com espaço ou caracteres de controle e base URL que
não seja https (http só em `localhost`, `127.0.0.1` e `::1`), com credenciais, query ou fragmento.

## Compatibilidade

A API pode acrescentar campos a qualquer momento. Campo desconhecido na resposta é ignorado, nunca
erro. Contadores que o contrato declara como `integer | string` usam `pinga.FlexInt`, que aceita os
dois.

## Segurança pós-quântica

A postura da Pinga sobre criptografia pós-quântica (TLS, assinatura de webhook e chaves) está em
[docs.pinga.api.br/seguranca-pos-quantica](https://docs.pinga.api.br/seguranca-pos-quantica).

## Versões

Cada versão é uma tag semântica (`vX.Y.Z`) neste repositório, servida pelo proxy do Go. O
workflow `release` (só por tag) confere que a tag bate com `pinga.Version`, roda as verificações e,
depois da aprovação no environment `release`, publica o release com atestado de proveniência gerado
por OIDC, sem token de longa duração. O environment e a primeira publicação ainda estão pendentes.

## Desenvolvimento

```bash
go test ./...                     # testes unitários (testing + httptest)
go run ./cmd/check-coverage       # gate de cobertura SDK × contrato
go run ./cmd/sync-contract        # atualiza openapi/openapi-public.json
PINGA_SMOKE_BASE_URL=http://localhost:8080 PINGA_SMOKE_PROVISION=1 go test ./smoke -v -count=1
```

O smoke (`smoke/smoke_test.go`) roda o SDK contra uma API de verdade, parametrizado por base URL;
sem `PINGA_SMOKE_BASE_URL` ele é pulado. Com `PINGA_SMOKE_PROVISION=1`, cria um tenant isolado na
stack de E2E local do monorepo (só em loopback).

### Gate de cobertura SDK × contrato

`go run ./cmd/check-coverage` compara o registro de operações do SDK (`operations.go`) com o
`openapi-public.json`. Falha quando:

- uma operação das tags em `sdk-coverage.json` não tem método no SDK;
- um método aponta para uma operação que não existe mais, ou que mudou de método, path ou
  exigência de `Idempotency-Key`;
- uma entrada do registro não é chamada por nenhum método;
- uma exclusão está vencida ou sem motivo.

Para deixar uma operação do escopo de fora, acrescente `{ "operationId": "...", "reason": "..." }`
em `exclusions`. O workflow `contract-drift` roda o mesmo gate, todo dia útil, contra o contrato
publicado em `https://docs.pinga.api.br/openapi-public.json`.

## Licença

MIT
