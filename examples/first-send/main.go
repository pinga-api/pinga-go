// Primeiro envio com o SDK Go da Pinga.
//
//	export PINGA_API_KEY="pg_test_..."
//	go run ./examples/first-send -to ana@exemplo.com.br -template resgate_de_brinde
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"time"

	pinga "github.com/pinga-api/pinga-go"
)

func main() {
	to := flag.String("to", "", "email do destinatário")
	template := flag.String("template", "", "slug de um template publicado")
	flag.Parse()
	if *to == "" || *template == "" {
		log.Fatal("use -to e -template")
	}

	client, err := pinga.NewClient() // lê PINGA_API_KEY
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := client.Emails.Send(ctx, &pinga.SendEmailParams{
		Template:  &pinga.TemplateRef{Slug: *template},
		Recipient: &pinga.Recipient{Email: *to},
		Variables: pinga.Object{"nome": "Ana"},
		Category:  "transactional",
	}, pinga.WithIdempotencyKey("exemplo-primeiro-envio-"+*to))
	if err != nil {
		var perr *pinga.Error
		if errors.As(err, &perr) {
			log.Fatalf("a API recusou: %s (type=%s, trace_id=%s)", perr.Title, perr.Type, perr.TraceID)
		}
		log.Fatal(err)
	}
	fmt.Printf("aceito: delivery_id=%s status=%s\n", res.DeliveryID, res.Status)
}
