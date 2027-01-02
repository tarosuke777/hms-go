package assetitems

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"hms/internal/auth"
)

type Handler struct{ s *Service }

func NewHandler(s *Service) *Handler { return &Handler{s} }

type assetItemFields struct {
	Category string  `json:"category" doc:"Asset item category" enum:"SAVING,INVESTMENT"`
	Name     string  `json:"name"`
	Note     *string `json:"note,omitempty"`
	Version  int     `json:"version,omitempty"`
}

type listInput struct{}
type getInput struct {
	ID int `path:"id"`
}
type createInput struct{ Body assetItemFields }
type updateInput struct {
	ID   int `path:"id"`
	Body assetItemFields
}
type output struct{ Body AssetItem }
type listOutput struct{ Body []AssetItem }

func RegisterRoutes(api huma.API, h *Handler) {
	sec := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listAssetItems", Method: http.MethodGet, Path: "/api/asset-items", Tags: []string{"Asset Items"}, Security: sec}, h.list)
	huma.Register(api, huma.Operation{OperationID: "getAssetItem", Method: http.MethodGet, Path: "/api/asset-items/{id}", Tags: []string{"Asset Items"}, Security: sec}, h.get)
	huma.Register(api, huma.Operation{OperationID: "createAssetItem", Method: http.MethodPost, Path: "/api/asset-items", Tags: []string{"Asset Items"}, Security: sec, DefaultStatus: http.StatusCreated}, h.create)
	huma.Register(api, huma.Operation{OperationID: "updateAssetItem", Method: http.MethodPut, Path: "/api/asset-items/{id}", Tags: []string{"Asset Items"}, Security: sec}, h.update)
	huma.Register(api, huma.Operation{OperationID: "deleteAssetItem", Method: http.MethodDelete, Path: "/api/asset-items/{id}", Tags: []string{"Asset Items"}, Security: sec, DefaultStatus: http.StatusNoContent}, h.delete)
}

func (h *Handler) user(c context.Context) (int, error) {
	p, ok := auth.PrincipalFromContext(c)
	if !ok {
		return 0, huma.Error401Unauthorized("valid access token required")
	}
	if h.s == nil {
		return 0, huma.Error503ServiceUnavailable("asset item service is not configured")
	}
	return p.ID, nil
}

func (h *Handler) list(c context.Context, _ *listInput) (*listOutput, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	v, e := h.s.List(c, u)
	if e != nil {
		return nil, assetItemError(e)
	}
	return &listOutput{v}, nil
}

func (h *Handler) get(c context.Context, in *getInput) (*output, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	v, e := h.s.Get(c, in.ID, u)
	if e != nil {
		return nil, assetItemError(e)
	}
	return &output{v}, nil
}

func (h *Handler) create(c context.Context, in *createInput) (*output, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	item := AssetItem{Category: in.Body.Category, Name: in.Body.Name, Note: in.Body.Note}
	v, e := h.s.Save(c, item, u)
	if e != nil {
		return nil, assetItemError(e)
	}
	return &output{v}, nil
}

func (h *Handler) update(c context.Context, in *updateInput) (*output, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	item := AssetItem{ID: in.ID, Category: in.Body.Category, Name: in.Body.Name, Note: in.Body.Note, Version: in.Body.Version}
	v, e := h.s.Save(c, item, u)
	if e != nil {
		return nil, assetItemError(e)
	}
	return &output{v}, nil
}

func (h *Handler) delete(c context.Context, in *getInput) (*struct{}, error) {
	u, e := h.user(c)
	if e != nil {
		return nil, e
	}
	if e = h.s.Delete(c, in.ID, u); e != nil {
		return nil, assetItemError(e)
	}
	return nil, nil
}

func assetItemError(e error) error {
	switch {
	case errors.Is(e, ErrInvalid):
		return huma.Error400BadRequest("invalid asset item data")
	case errors.Is(e, ErrNotFound):
		return huma.Error404NotFound("asset item not found")
	case errors.Is(e, ErrConflict):
		return huma.Error409Conflict("asset item has been updated; reload and retry")
	default:
		slog.Error("manage asset item", "err", e)
		return huma.Error500InternalServerError("could not manage asset item")
	}
}
