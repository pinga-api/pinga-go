package pinga

import (
	"context"
	"strconv"
)

// TemplatesService gerencia templates. Criar já publica a versão 1; Update grava um rascunho e
// Publish o promove à próxima versão. Versões publicadas são imutáveis.
type TemplatesService struct{ c *Client }

func idPath(id string) map[string]string { return map[string]string{"id": id} }

func versionPath(id string, version int) map[string]string {
	return map[string]string{"id": id, "n": strconv.Itoa(version)}
}

// Create cria um template e publica a versão 1.
func (s *TemplatesService) Create(ctx context.Context, params *CreateTemplateParams, opts ...RequestOption) (*Template, error) {
	out := &Template{}
	if err := s.c.request(ctx, "createTemplate", call{body: params}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// List devolve a primeira página de templates. Use Page.All para percorrer todas.
func (s *TemplatesService) List(ctx context.Context, params *ListTemplatesParams, opts ...RequestOption) (*Page[TemplateListItem], error) {
	return paginate[TemplateListItem](ctx, s.c, "listTemplates", call{query: encodeQuery(params)}, opts)
}

// Get lê um template pelo ID. params pode ser nil.
func (s *TemplatesService) Get(ctx context.Context, id string, params *GetTemplateParams, opts ...RequestOption) (*Template, error) {
	out := &Template{}
	if err := s.c.request(ctx, "getTemplate", call{path: idPath(id), query: encodeQuery(params)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// GetBySlug lê um template pelo slug. params pode ser nil.
func (s *TemplatesService) GetBySlug(ctx context.Context, slug string, params *GetTemplateParams, opts ...RequestOption) (*Template, error) {
	out := &Template{}
	if err := s.c.request(ctx, "getTemplateBySlug", call{path: map[string]string{"slug": slug}, query: encodeQuery(params)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Update grava um rascunho. Para valer nos envios, publique com Publish.
func (s *TemplatesService) Update(ctx context.Context, id string, params *UpdateTemplateParams, opts ...RequestOption) (*Template, error) {
	out := &Template{}
	if err := s.c.request(ctx, "updateTemplate", call{path: idPath(id), body: params}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Delete apaga um template. params pode ser nil.
func (s *TemplatesService) Delete(ctx context.Context, id string, params *DeleteTemplateParams, opts ...RequestOption) error {
	return s.c.request(ctx, "deleteTemplate", call{path: idPath(id), query: encodeQuery(params), body: bodyOrNil(params)}, nil, opts)
}

// DeletionPreflight diz o que impede a exclusão agora, antes de tentar.
func (s *TemplatesService) DeletionPreflight(ctx context.Context, id string, opts ...RequestOption) (*TemplateDeletionPreflight, error) {
	out := &TemplateDeletionPreflight{}
	if err := s.c.request(ctx, "getTemplateDeletionPreflight", call{path: idPath(id)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// ListVersions devolve a primeira página das versões de um template.
func (s *TemplatesService) ListVersions(ctx context.Context, id string, params *ListTemplateVersionsParams, opts ...RequestOption) (*Page[TemplateVersion], error) {
	return paginate[TemplateVersion](ctx, s.c, "listTemplateVersions", call{path: idPath(id), query: encodeQuery(params)}, opts)
}

// Publish promove o rascunho à próxima versão publicada. params pode ser nil.
func (s *TemplatesService) Publish(ctx context.Context, id string, params *PublishTemplateParams, opts ...RequestOption) (*Template, error) {
	out := &Template{}
	if err := s.c.request(ctx, "publishTemplate", call{path: idPath(id), body: bodyOrNil(params)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// DiscardDraft descarta o rascunho.
func (s *TemplatesService) DiscardDraft(ctx context.Context, id string, opts ...RequestOption) error {
	return s.c.request(ctx, "discardTemplateDraft", call{path: idPath(id)}, nil, opts)
}

// Archive arquiva um template. params pode ser nil.
func (s *TemplatesService) Archive(ctx context.Context, id string, params *ArchiveTemplateParams, opts ...RequestOption) (*Template, error) {
	out := &Template{}
	if err := s.c.request(ctx, "archiveTemplate", call{path: idPath(id), body: bodyOrNil(params)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Unarchive desarquiva um template.
func (s *TemplatesService) Unarchive(ctx context.Context, id string, opts ...RequestOption) (*Template, error) {
	out := &Template{}
	if err := s.c.request(ctx, "unarchiveTemplate", call{path: idPath(id)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Preview renderiza o template com variáveis de exemplo. params pode ser nil.
func (s *TemplatesService) Preview(ctx context.Context, id string, params *PreviewTemplateParams, opts ...RequestOption) (*PreviewTemplateResponse, error) {
	if params == nil {
		params = &PreviewTemplateParams{}
	}
	out := &PreviewTemplateResponse{}
	if err := s.c.request(ctx, "previewTemplate", call{path: idPath(id), query: encodeQuery(params), body: params}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// DiffVersion compara uma versão com outra (padrão: a anterior). params pode ser nil.
func (s *TemplatesService) DiffVersion(ctx context.Context, id string, version int, params *DiffTemplateVersionParams, opts ...RequestOption) (*DiffTemplateVersionResponse, error) {
	out := &DiffTemplateVersionResponse{}
	if err := s.c.request(ctx, "diffTemplateVersion", call{path: versionPath(id, version), query: encodeQuery(params)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// RestoreVersion publica uma cópia de uma versão antiga como a próxima versão. params pode ser nil.
func (s *TemplatesService) RestoreVersion(ctx context.Context, id string, version int, params *RestoreTemplateVersionParams, opts ...RequestOption) (*RestoreTemplateVersionResponse, error) {
	out := &RestoreTemplateVersionResponse{}
	if err := s.c.request(ctx, "restoreTemplateVersion", call{path: versionPath(id, version), body: bodyOrNil(params)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Export exporta a versão ativa num envelope que Import aceita de volta. params pode ser nil.
func (s *TemplatesService) Export(ctx context.Context, id string, params *ExportTemplateParams, opts ...RequestOption) (*TemplateExport, error) {
	out := &TemplateExport{}
	if err := s.c.request(ctx, "exportTemplate", call{path: idPath(id), query: encodeQuery(params)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// ExportVersion exporta uma versão específica. params pode ser nil.
func (s *TemplatesService) ExportVersion(ctx context.Context, id string, version int, params *ExportTemplateParams, opts ...RequestOption) (*TemplateExport, error) {
	out := &TemplateExport{}
	if err := s.c.request(ctx, "exportTemplateVersion", call{path: versionPath(id, version), query: encodeQuery(params)}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}

// Import cria um template a partir de um envelope de exportação. options pode ser nil.
func (s *TemplatesService) Import(ctx context.Context, envelope *TemplateExport, options *ImportTemplateOptions, opts ...RequestOption) (*ImportTemplateResponse, error) {
	out := &ImportTemplateResponse{}
	if err := s.c.request(ctx, "importTemplate", call{query: encodeQuery(options), body: envelope}, out, opts); err != nil {
		return nil, err
	}
	return out, nil
}
