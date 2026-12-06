package pinga

import (
	"context"
	"errors"
	"net/url"
	"testing"
)

func pages(t *testing.T) *fakeAPI {
	return newFakeAPI(t,
		reply{status: 200, body: `{"data":[{"id":"a"},{"id":"b"}],"has_more":true,"next_cursor":"c2"}`},
		reply{status: 200, body: `{"data":[{"id":"c"}],"has_more":true,"next_cursor":"c3"}`},
		reply{status: 200, body: `{"data":[{"id":"d"}],"has_more":false,"next_cursor":null}`},
	)
}

func TestListReturnsFirstPage(t *testing.T) {
	f := pages(t)
	c, _ := newTestClient(t, f)
	p, err := c.Deliveries.List(context.Background(), &ListDeliveriesParams{Status: "bounced", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Data) != 2 || !p.HasNextPage() || p.NextCursor != "c2" {
		t.Errorf("page = %+v", p)
	}
	if len(f.requests()) != 1 {
		t.Errorf("requisições = %d", len(f.requests()))
	}
}

func TestAllFollowsNextCursor(t *testing.T) {
	f := pages(t)
	c, _ := newTestClient(t, f)
	p, err := c.Deliveries.List(context.Background(), &ListDeliveriesParams{Status: "bounced", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for d, err := range p.All(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	if want := "a,b,c,d"; join(ids) != want {
		t.Errorf("ids = %v", ids)
	}
	r := f.requests()
	q0, _ := url.ParseQuery(r[0].Query)
	q2, _ := url.ParseQuery(r[2].Query)
	if q0.Has("cursor") || q2.Get("cursor") != "c3" || q2.Get("status") != "bounced" || q2.Get("limit") != "2" {
		t.Errorf("queries = %q, %q", r[0].Query, r[2].Query)
	}
}

func TestStopsWhenHasMoreWithoutCursor(t *testing.T) {
	f := newFakeAPI(t, reply{status: 200, body: `{"data":[{"id":"a"}],"has_more":true,"next_cursor":null}`})
	c, _ := newTestClient(t, f)
	p, err := c.Suppressions.List(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for range p.All(context.Background()) {
		n++
	}
	if n != 1 || len(f.requests()) != 1 || p.HasNextPage() {
		t.Errorf("itens = %d, requisições = %d", n, len(f.requests()))
	}
	if _, err := p.NextPage(context.Background()); !errors.Is(err, ErrNoNextPage) {
		t.Errorf("err = %v", err)
	}
}

func TestBreakingIterationStopsFetching(t *testing.T) {
	f := pages(t)
	c, _ := newTestClient(t, f)
	p, _ := c.Deliveries.List(context.Background(), nil)
	for d := range p.All(context.Background()) {
		if d.ID == "b" {
			break
		}
	}
	if len(f.requests()) != 1 {
		t.Errorf("requisições = %d", len(f.requests()))
	}
}

func TestNextPageStartsFromGivenCursor(t *testing.T) {
	f := pages(t)
	c, _ := newTestClient(t, f)
	p, err := c.Webhooks.List(context.Background(), &ListWebhooksParams{Cursor: "inicio"})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.requests()[0].Query; got != "cursor=inicio" {
		t.Errorf("query = %q", got)
	}
	next, err := p.NextPage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if next.Data[0].ID != "c" || f.requests()[1].Query != "cursor=c2" {
		t.Errorf("next = %+v, query = %q", next, f.requests()[1].Query)
	}
}

func TestIterationSurfacesError(t *testing.T) {
	f := newFakeAPI(t,
		reply{status: 200, body: `{"data":[{"id":"a"}],"has_more":true,"next_cursor":"c2"}`},
		reply{status: 404, body: `{"type":"https://pinga.api.br/errors/not-found"}`},
	)
	c, _ := newTestClient(t, f)
	p, _ := c.Templates.List(context.Background(), nil)
	var gotErr error
	n := 0
	for _, err := range p.All(context.Background()) {
		if err != nil {
			gotErr = err
			break
		}
		n++
	}
	var perr *Error
	if n != 1 || !errors.As(gotErr, &perr) || perr.Status != 404 {
		t.Errorf("n = %d, err = %v", n, gotErr)
	}
}

func join(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += ","
		}
		out += v
	}
	return out
}
