package pinga

import (
	"context"
	"errors"
	"iter"
	"net/url"
)

// Page é uma página de uma listagem paginada por cursor opaco.
type Page[T any] struct {
	Data       []T    `json:"data"`
	HasMore    bool   `json:"has_more"`
	NextCursor string `json:"next_cursor"`

	fetch func(ctx context.Context, cursor string) (*Page[T], error)
}

// ErrNoNextPage é devolvido por NextPage quando HasNextPage é false.
var ErrNoNextPage = errors.New("pinga: não há próxima página: confira HasNextPage antes")

// HasNextPage diz se há próxima página. Exige `has_more` e um cursor: sem cursor, a iteração
// para em vez de repetir a página.
func (p *Page[T]) HasNextPage() bool { return p.HasMore && p.NextCursor != "" }

// NextPage busca a próxima página com o cursor desta.
func (p *Page[T]) NextPage(ctx context.Context) (*Page[T], error) {
	if !p.HasNextPage() {
		return nil, ErrNoNextPage
	}
	return p.fetch(ctx, p.NextCursor)
}

// All percorre os itens desta página e das seguintes, buscando-as sob demanda:
//
//	for d, err := range page.All(ctx) {
//		if err != nil { return err }
//		...
//	}
//
// Um erro encerra a iteração.
func (p *Page[T]) All(ctx context.Context) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		page := p
		for {
			for _, item := range page.Data {
				if !yield(item, nil) {
					return
				}
			}
			if !page.HasNextPage() {
				return
			}
			next, err := page.NextPage(ctx)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			page = next
		}
	}
}

// paginate busca a primeira página de uma listagem; cada página seguinte é um request com o
// cursor da anterior.
func paginate[T any](ctx context.Context, c *Client, operationID string, args call, opts []RequestOption) (*Page[T], error) {
	if args.query == nil {
		args.query = url.Values{}
	}
	var fetch func(ctx context.Context, cursor string) (*Page[T], error)
	fetch = func(ctx context.Context, cursor string) (*Page[T], error) {
		q := url.Values{}
		for k, v := range args.query {
			q[k] = v
		}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		page := &Page[T]{}
		if err := c.request(ctx, operationID, call{path: args.path, query: q, body: args.body}, page, opts); err != nil {
			return nil, err
		}
		page.fetch = fetch
		return page, nil
	}
	return fetch(ctx, args.query.Get("cursor"))
}
