package handlers

import (
	"errors"
	"net/http"

	zh "go.zerohttp.dev/zerohttp/v2"
	"go.zerohttp.dev/zerohttp/v2/openapi"

	"go.zerohttp.dev/starter/internal/models"
	"go.zerohttp.dev/starter/internal/store"
)

// WidgetHandler serves the widget endpoints.
type WidgetHandler struct {
	Store store.Store
}

// NewWidgetHandler returns a widget handler backed by store.
func NewWidgetHandler(s store.Store) *WidgetHandler {
	return &WidgetHandler{Store: s}
}

// List returns widgets.
func (h *WidgetHandler) List(w http.ResponseWriter, r *http.Request, req *models.WidgetsListRequest) (*models.WidgetsListResponse, error) {
	limit := 0
	if req.Limit != nil {
		limit = *req.Limit
	}

	widgets, err := h.Store.ListWidgets(r.Context(), limit)
	if err != nil {
		return nil, err
	}

	out := make([]models.WidgetResponse, len(widgets))
	for i, widget := range widgets {
		out[i] = models.WidgetFromStore(widget).Response()
	}
	return &models.WidgetsListResponse{Widgets: out}, nil
}

// Create adds a widget.
func (h *WidgetHandler) Create(w http.ResponseWriter, r *http.Request, req *models.WidgetCreateRequest) (*models.WidgetResponse, error) {
	widget, err := h.Store.CreateWidget(r.Context(), req.Name)
	if err != nil {
		return nil, err
	}
	resp := models.WidgetFromStore(widget).Response()
	return &resp, nil
}

// Get returns a single widget.
func (h *WidgetHandler) Get(w http.ResponseWriter, r *http.Request, req *models.WidgetPathRequest) (*models.WidgetResponse, error) {
	widget, err := h.Store.WidgetByID(r.Context(), req.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, widgetNotFound()
		}
		return nil, err
	}
	resp := models.WidgetFromStore(widget).Response()
	return &resp, nil
}

// Update renames a widget.
func (h *WidgetHandler) Update(w http.ResponseWriter, r *http.Request, req *models.WidgetUpdateRequest) (*models.WidgetResponse, error) {
	if req.Name == nil {
		return nil, zh.NewProblemDetail(http.StatusBadRequest, "Provide a name.")
	}

	widget, err := h.Store.UpdateWidget(r.Context(), req.ID, *req.Name)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, widgetNotFound()
		}
		return nil, err
	}
	resp := models.WidgetFromStore(widget).Response()
	return &resp, nil
}

// Delete removes a widget.
func (h *WidgetHandler) Delete(w http.ResponseWriter, r *http.Request, req *models.WidgetPathRequest) (*openapi.NoContent, error) {
	if err := h.Store.DeleteWidget(r.Context(), req.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, widgetNotFound()
		}
		return nil, err
	}
	return &openapi.NoContent{}, nil
}

// RegisterRoutes registers the widget endpoints.
func (h *WidgetHandler) RegisterRoutes(api zh.Router) {
	api.GET("/api/widgets", openapi.Handler[models.WidgetsListRequest, models.WidgetsListResponse](
		openapi.Endpoint{
			OperationID: "listWidgets",
			Summary:     "List widgets",
			Tags:        []string{"widgets"},
		},
		h.List,
	))

	api.POST("/api/widgets", openapi.Handler[models.WidgetCreateRequest, models.WidgetResponse](
		openapi.Endpoint{
			OperationID: "createWidget",
			Summary:     "Create a widget",
			Tags:        []string{"widgets"},
			Status:      http.StatusCreated,
		},
		h.Create,
	))

	api.GET("/api/widgets/{id}", openapi.Handler[models.WidgetPathRequest, models.WidgetResponse](
		openapi.Endpoint{
			OperationID: "getWidget",
			Summary:     "Get a widget",
			Tags:        []string{"widgets"},
		},
		h.Get,
	))

	api.PATCH("/api/widgets/{id}", openapi.Handler[models.WidgetUpdateRequest, models.WidgetResponse](
		openapi.Endpoint{
			OperationID: "updateWidget",
			Summary:     "Rename a widget",
			Tags:        []string{"widgets"},
		},
		h.Update,
	))

	api.DELETE("/api/widgets/{id}", openapi.Handler[models.WidgetPathRequest, openapi.NoContent](
		openapi.Endpoint{
			OperationID: "deleteWidget",
			Summary:     "Delete a widget",
			Tags:        []string{"widgets"},
		},
		h.Delete,
	))
}

func widgetNotFound() error {
	return zh.NewProblemDetail(http.StatusNotFound, "Widget not found.")
}
