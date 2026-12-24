package businesses

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"hms/internal/auth"
)

type Handler struct{ service *Service }

func NewHandler(s *Service) *Handler { return &Handler{service: s} }

type IDInput struct {
	ID int `path:"id" doc:"Business ID"`
}
type ListOutput struct{ Body []BusinessResponse }
type BusinessOutput struct{ Body BusinessResponse }
type CanvasOutput struct{ Body CanvasResponse }
type BusinessResponse struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Genre     string    `json:"genre"`
	Status    string    `json:"status"`
	Overview  string    `json:"overview"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedBy int       `json:"createdBy"`
	UpdatedBy int       `json:"updatedBy"`
	Version   int       `json:"version"`
}
type CanvasResponse struct {
	ID                    int       `json:"id"`
	BusinessID            int       `json:"businessId"`
	CustomerSegments      *string   `json:"customerSegments"`
	ValueProposition      *string   `json:"valueProposition"`
	Channels              *string   `json:"channels"`
	CustomerRelationships *string   `json:"customerRelationships"`
	RevenueStreams        *string   `json:"revenueStreams"`
	KeyResources          *string   `json:"keyResources"`
	KeyActivities         *string   `json:"keyActivities"`
	KeyPartners           *string   `json:"keyPartners"`
	CostStructure         *string   `json:"costStructure"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
	CreatedBy             int       `json:"createdBy"`
	UpdatedBy             int       `json:"updatedBy"`
	Version               int       `json:"version"`
}
type CreateInput struct {
	Body struct {
		Name     string `json:"name"`
		Genre    string `json:"genre"`
		Status   string `json:"status"`
		Overview string `json:"overview"`
	}
}
type UpdateInput struct {
	ID   int `path:"id"`
	Body struct {
		Name     string `json:"name"`
		Genre    string `json:"genre"`
		Status   string `json:"status"`
		Overview string `json:"overview"`
		Version  int    `json:"version"`
	}
}
type CanvasInput struct {
	ID   int `path:"id"`
	Body struct {
		CustomerSegments      *string `json:"customerSegments,omitempty"`
		ValueProposition      *string `json:"valueProposition,omitempty"`
		Channels              *string `json:"channels,omitempty"`
		CustomerRelationships *string `json:"customerRelationships,omitempty"`
		RevenueStreams        *string `json:"revenueStreams,omitempty"`
		KeyResources          *string `json:"keyResources,omitempty"`
		KeyActivities         *string `json:"keyActivities,omitempty"`
		KeyPartners           *string `json:"keyPartners,omitempty"`
		CostStructure         *string `json:"costStructure,omitempty"`
		Version               int     `json:"version,omitempty"`
	}
}

func RegisterRoutes(api huma.API, h *Handler) {
	sec := []map[string][]string{{"bearerAuth": {}}}
	op := func(id, method, path, summary string, status int) huma.Operation {
		return huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Tags: []string{"Businesses"}, DefaultStatus: status, Errors: []int{400, 401, 404, 409, 500, 503}, Security: sec}
	}
	huma.Register(api, op("listBusinesses", http.MethodGet, "/api/businesses", "List businesses", 200), h.list)
	huma.Register(api, op("getBusiness", http.MethodGet, "/api/businesses/{id}", "Get a business", 200), h.get)
	huma.Register(api, op("createBusiness", http.MethodPost, "/api/businesses", "Create a business", 201), h.create)
	huma.Register(api, op("updateBusiness", http.MethodPut, "/api/businesses/{id}", "Update a business", 200), h.update)
	huma.Register(api, op("deleteBusiness", http.MethodDelete, "/api/businesses/{id}", "Delete a business", 204), h.delete)
	huma.Register(api, op("getBusinessModelCanvas", http.MethodGet, "/api/businesses/{id}/canvas", "Get a business model canvas", 200), h.getCanvas)
	huma.Register(api, op("createBusinessModelCanvas", http.MethodPost, "/api/businesses/{id}/canvas", "Create a business model canvas", 201), h.createCanvas)
	huma.Register(api, op("updateBusinessModelCanvas", http.MethodPut, "/api/businesses/{id}/canvas", "Update a business model canvas", 200), h.updateCanvas)
	huma.Register(api, op("deleteBusinessModelCanvas", http.MethodDelete, "/api/businesses/{id}/canvas", "Delete a business model canvas", 204), h.deleteCanvas)
}
func (h *Handler) owner(ctx context.Context) (int, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return 0, huma.Error401Unauthorized("valid access token required")
	}
	if h.service == nil {
		return 0, huma.Error503ServiceUnavailable("business service is not configured")
	}
	return p.ID, nil
}
func (h *Handler) list(ctx context.Context, _ *struct{}) (*ListOutput, error) {
	o, e := h.owner(ctx)
	if e != nil {
		return nil, e
	}
	bs, e := h.service.List(ctx, o)
	if e != nil {
		return nil, apiError(e)
	}
	out := &ListOutput{Body: make([]BusinessResponse, 0, len(bs))}
	for _, b := range bs {
		out.Body = append(out.Body, businessResponse(b))
	}
	return out, nil
}
func (h *Handler) get(ctx context.Context, r *IDInput) (*BusinessOutput, error) {
	o, e := h.owner(ctx)
	if e != nil {
		return nil, e
	}
	b, e := h.service.Get(ctx, r.ID, o)
	if e != nil {
		return nil, apiError(e)
	}
	return &BusinessOutput{businessResponse(b)}, nil
}
func (h *Handler) create(ctx context.Context, r *CreateInput) (*BusinessOutput, error) {
	o, e := h.owner(ctx)
	if e != nil {
		return nil, e
	}
	b, e := h.service.Create(ctx, Business{Name: r.Body.Name, Genre: r.Body.Genre, Status: r.Body.Status, Overview: r.Body.Overview}, o)
	if e != nil {
		return nil, apiError(e)
	}
	return &BusinessOutput{businessResponse(b)}, nil
}
func (h *Handler) update(ctx context.Context, r *UpdateInput) (*BusinessOutput, error) {
	o, e := h.owner(ctx)
	if e != nil {
		return nil, e
	}
	b, e := h.service.Update(ctx, Business{ID: r.ID, Name: r.Body.Name, Genre: r.Body.Genre, Status: r.Body.Status, Overview: r.Body.Overview}, r.Body.Version, o)
	if e != nil {
		return nil, apiError(e)
	}
	return &BusinessOutput{businessResponse(b)}, nil
}
func (h *Handler) delete(ctx context.Context, r *IDInput) (*struct{}, error) {
	o, e := h.owner(ctx)
	if e != nil {
		return nil, e
	}
	if e = h.service.Delete(ctx, r.ID, o); e != nil {
		return nil, apiError(e)
	}
	return nil, nil
}
func (h *Handler) getCanvas(ctx context.Context, r *IDInput) (*CanvasOutput, error) {
	o, e := h.owner(ctx)
	if e != nil {
		return nil, e
	}
	c, e := h.service.GetCanvas(ctx, r.ID, o)
	if e != nil {
		return nil, apiError(e)
	}
	return &CanvasOutput{canvasResponse(c)}, nil
}
func canvasFrom(r *CanvasInput) Canvas {
	return Canvas{BusinessID: r.ID, CustomerSegments: r.Body.CustomerSegments, ValueProposition: r.Body.ValueProposition, Channels: r.Body.Channels, CustomerRelationships: r.Body.CustomerRelationships, RevenueStreams: r.Body.RevenueStreams, KeyResources: r.Body.KeyResources, KeyActivities: r.Body.KeyActivities, KeyPartners: r.Body.KeyPartners, CostStructure: r.Body.CostStructure}
}
func (h *Handler) createCanvas(ctx context.Context, r *CanvasInput) (*CanvasOutput, error) {
	o, e := h.owner(ctx)
	if e != nil {
		return nil, e
	}
	c, e := h.service.SaveCanvas(ctx, canvasFrom(r), 0, o, true)
	if e != nil {
		return nil, apiError(e)
	}
	return &CanvasOutput{canvasResponse(c)}, nil
}
func (h *Handler) updateCanvas(ctx context.Context, r *CanvasInput) (*CanvasOutput, error) {
	o, e := h.owner(ctx)
	if e != nil {
		return nil, e
	}
	old, e := h.service.GetCanvas(ctx, r.ID, o)
	if e != nil {
		return nil, apiError(e)
	}
	c := canvasFrom(r)
	c.ID = old.ID
	c, e = h.service.SaveCanvas(ctx, c, r.Body.Version, o, false)
	if e != nil {
		return nil, apiError(e)
	}
	return &CanvasOutput{canvasResponse(c)}, nil
}
func (h *Handler) deleteCanvas(ctx context.Context, r *IDInput) (*struct{}, error) {
	o, e := h.owner(ctx)
	if e != nil {
		return nil, e
	}
	if e = h.service.DeleteCanvas(ctx, r.ID, o); e != nil {
		return nil, apiError(e)
	}
	return nil, nil
}
func apiError(e error) error {
	switch {
	case errors.Is(e, ErrInvalid):
		return huma.Error400BadRequest("invalid business data")
	case errors.Is(e, ErrNotFound), errors.Is(e, ErrCanvasNotFound):
		return huma.Error404NotFound("business resource not found")
	case errors.Is(e, ErrVersionConflict):
		return huma.Error409Conflict("resource has been updated; reload and retry")
	default:
		slog.Error("manage business", "err", e)
		return huma.Error500InternalServerError("could not manage business")
	}
}
func businessResponse(b Business) BusinessResponse {
	return BusinessResponse{b.ID, b.Name, b.Genre, b.Status, b.Overview, b.CreatedAt, b.UpdatedAt, b.CreatedBy, b.UpdatedBy, b.Version}
}
func canvasResponse(c Canvas) CanvasResponse {
	return CanvasResponse{c.ID, c.BusinessID, c.CustomerSegments, c.ValueProposition, c.Channels, c.CustomerRelationships, c.RevenueStreams, c.KeyResources, c.KeyActivities, c.KeyPartners, c.CostStructure, c.CreatedAt, c.UpdatedAt, c.CreatedBy, c.UpdatedBy, c.Version}
}
