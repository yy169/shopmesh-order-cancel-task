package order

import (
	"errors"
	"net/http"

	"github.com/yy169/shopmesh/internal/httpx"
)

// Handler returns the order service's HTTP routes.
func Handler(s *Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "order"})
	})
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			CustomerID string `json:"customer_id"`
			Lines      []Line `json:"lines"`
		}
		if err := httpx.DecodeJSON(r, &req, false); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body: "+err.Error())
			return
		}
		o, err := s.Create(r.Context(), req.CustomerID, req.Lines)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, o)
	})
	mux.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		orders := s.List(r.URL.Query().Get("customer_id"))
		if orders == nil {
			orders = []Order{}
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"orders": orders})
	})
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Get(r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, o)
	})
	mux.HandleFunc("GET /orders/{id}/events", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Get(r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"order_id": o.ID, "events": o.Events()})
	})
	mux.HandleFunc("POST /orders/{id}/pay", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Pay(r.Context(), r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, o)
	})
	mux.HandleFunc("POST /orders/{id}/ship", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Ship(r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, o)
	})
	mux.HandleFunc("POST /orders/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Reason string `json:"reason"`
		}
		if err := httpx.DecodeJSON(r, &req, true); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body: "+err.Error())
			return
		}
		o, err := s.Cancel(r.Context(), r.PathValue("id"), req.Reason)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, o)
	})
	return mux
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, ErrUnknownSKU):
		httpx.WriteError(w, http.StatusBadRequest, "UNKNOWN_SKU", err.Error())
	case errors.Is(err, ErrInsufficient):
		httpx.WriteError(w, http.StatusConflict, "INSUFFICIENT_STOCK", err.Error())
	case errors.Is(err, ErrNotCancellable):
		httpx.WriteError(w, http.StatusConflict, "ORDER_NOT_CANCELLABLE", err.Error())
	case errors.Is(err, ErrInvalidState):
		httpx.WriteError(w, http.StatusConflict, "INVALID_STATE", err.Error())
	case errors.Is(err, ErrInventoryUnavailable):
		httpx.WriteError(w, http.StatusBadGateway, "INVENTORY_UNAVAILABLE", err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
	}
}
