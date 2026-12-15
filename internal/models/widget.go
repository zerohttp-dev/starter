package models

import (
	"time"

	"go.zerohttp.dev/starter/internal/store"
)

// Widget is the internal representation of a widget.
type Widget struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// WidgetResponse is the JSON response body for a widget.
type WidgetResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// WidgetCreateRequest is the body of POST /api/widgets.
type WidgetCreateRequest struct {
	Name string `json:"name" validate:"required,min=1,max=80"`
}

// WidgetUpdateRequest is the body of PATCH /api/widgets/{id}.
type WidgetUpdateRequest struct {
	ID   string  `path:"id" validate:"required"`
	Name *string `json:"name" validate:"omitempty,min=1,max=80"`
}

// WidgetPathRequest is the request for routes addressing a single widget.
type WidgetPathRequest struct {
	ID string `path:"id" validate:"required"`
}

// WidgetsListRequest is the query for GET /api/widgets.
type WidgetsListRequest struct {
	Limit *int `query:"limit" validate:"min=1,max=100"`
}

// WidgetsListResponse is the body of GET /api/widgets.
type WidgetsListResponse struct {
	Widgets []WidgetResponse `json:"widgets"`
}

// WidgetFromStore adapts a stored widget to the API model.
func WidgetFromStore(w store.Widget) Widget {
	return Widget{
		ID:        w.ID,
		Name:      w.Name,
		CreatedAt: w.CreatedAt,
		UpdatedAt: w.UpdatedAt,
	}
}

// Response converts the model to its JSON response body.
func (w Widget) Response() WidgetResponse {
	return WidgetResponse{
		ID:        w.ID,
		Name:      w.Name,
		CreatedAt: w.CreatedAt,
		UpdatedAt: w.UpdatedAt,
	}
}
