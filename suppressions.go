package pinga

import "context"

// SuppressionsService gerencia supressões: endereços que não recebem mais nada (bounce,
// reclamação ou bloqueio manual).
type SuppressionsService struct{ c *Client }

// Create suprime um endereço. Responde 200 se ele já estava suprimido.
func (s *SuppressionsService) Create(ctx context.Context, params *CreateSuppressionParams, opts ...RequestOption) (*Suppression, error) {
	out := &Suppression{}
	if err := s.c.request(ctx, "createSuppression", call{body: params}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// List devolve a primeira página de supressões. Use Page.All para percorrer todas.
func (s *SuppressionsService) List(ctx context.Context, params *ListSuppressionsParams, opts ...RequestOption) (*Page[Suppression], error) {
	return paginate[Suppression](ctx, s.c, "listSuppressions", call{query: encodeQuery(params)}, opts)
}

// Delete remove a supressão de um endereço.
func (s *SuppressionsService) Delete(ctx context.Context, email string, opts ...RequestOption) error {
	return s.c.request(ctx, "deleteSuppression", call{path: map[string]string{"email": email}}, nil, opts)
}
