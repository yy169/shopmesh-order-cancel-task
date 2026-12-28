package order

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	ErrNotFound       = errors.New("order not found")
	ErrValidation     = errors.New("validation error")
	ErrUnknownSKU     = errors.New("unknown sku")
	ErrInsufficient   = errors.New("insufficient stock")
	ErrInvalidState   = errors.New("invalid state")
	ErrNotCancellable = errors.New("order not cancellable")
)

// Inventory is what the service needs from inventory-svc.
type Inventory interface {
	Reserve(ctx context.Context, orderID string, lines []Line) (ReservationInfo, error)
	Commit(ctx context.Context, reservationID string) (ReservationInfo, error)
	Release(ctx context.Context, reservationID string) (ReservationInfo, error)
}

// Service holds the order use cases.
type Service struct {
	store   *Store
	inv     Inventory
	catalog map[string]int64
	now     func() time.Time

	locksMu sync.Mutex
	locks   map[string]*sync.Mutex
}

// NewService wires a service.
func NewService(store *Store, inv Inventory, catalog map[string]int64) *Service {
	return &Service{store: store, inv: inv, catalog: catalog, now: time.Now, locks: map[string]*sync.Mutex{}}
}

// lock serialises state changes of one order (calls to inventory included).
func (s *Service) lock(id string) func() {
	s.locksMu.Lock()
	m, ok := s.locks[id]
	if !ok {
		m = &sync.Mutex{}
		s.locks[id] = m
	}
	s.locksMu.Unlock()
	m.Lock()
	return m.Unlock
}

// Get returns one order.
func (s *Service) Get(id string) (Order, error) {
	o, ok := s.store.Get(id)
	if !ok {
		return Order{}, ErrNotFound
	}
	return o, nil
}

// List returns orders, optionally for one customer.
func (s *Service) List(customerID string) []Order { return s.store.List(customerID) }

// Create prices the lines, reserves stock and stores a pending_payment order.
func (s *Service) Create(ctx context.Context, customerID string, lines []Line) (Order, error) {
	customerID = strings.TrimSpace(customerID)
	if customerID == "" {
		return Order{}, fmt.Errorf("%w: customer_id is required", ErrValidation)
	}
	if len(lines) == 0 {
		return Order{}, fmt.Errorf("%w: lines must not be empty", ErrValidation)
	}
	var (
		priced []OrderLine
		total  int64
	)
	for _, l := range lines {
		if l.SKU == "" || l.Qty <= 0 {
			return Order{}, fmt.Errorf("%w: each line needs a sku and qty > 0", ErrValidation)
		}
		p, ok := s.catalog[l.SKU]
		if !ok {
			return Order{}, fmt.Errorf("%w: %s", ErrUnknownSKU, l.SKU)
		}
		priced = append(priced, OrderLine{SKU: l.SKU, Qty: l.Qty, UnitPriceCents: p})
		total += p * int64(l.Qty)
	}
	id := s.store.NextID()
	res, err := s.inv.Reserve(ctx, id, lines)
	if err != nil {
		return Order{}, mapInventoryErr(err)
	}
	now := s.now().UTC()
	o := Order{
		ID:            id,
		CustomerID:    customerID,
		Lines:         priced,
		TotalCents:    total,
		Status:        StatusPendingPayment,
		ReservationID: res.ID,
		CreatedAt:     now,
		UpdatedAt:     now,
		events:        []Event{{Type: "created", At: now}},
	}
	s.store.Put(o)
	return o, nil
}

// Pay commits the reservation and marks the order paid.
func (s *Service) Pay(ctx context.Context, id string) (Order, error) {
	defer s.lock(id)()
	o, ok := s.store.Get(id)
	if !ok {
		return Order{}, ErrNotFound
	}
	if o.Status != StatusPendingPayment {
		return Order{}, fmt.Errorf("%w: order is %s", ErrInvalidState, o.Status)
	}
	if _, err := s.inv.Commit(ctx, o.ReservationID); err != nil {
		return Order{}, mapInventoryErr(err)
	}
	now := s.now().UTC()
	o.Status = StatusPaid
	o.UpdatedAt = now
	o.events = append(o.events, Event{Type: "paid", At: now})
	s.store.Put(o)
	return o, nil
}

// Ship marks a paid order as shipped.
func (s *Service) Ship(id string) (Order, error) {
	defer s.lock(id)()
	o, ok := s.store.Get(id)
	if !ok {
		return Order{}, ErrNotFound
	}
	if o.Status != StatusPaid {
		return Order{}, fmt.Errorf("%w: order is %s", ErrInvalidState, o.Status)
	}
	now := s.now().UTC()
	o.Status = StatusShipped
	o.UpdatedAt = now
	o.events = append(o.events, Event{Type: "shipped", At: now})
	s.store.Put(o)
	return o, nil
}

// MaxCancelReasonRunes bounds the free-text cancel reason, counted in
// characters after trimming surrounding whitespace.
const MaxCancelReasonRunes = 200

// Cancel cancels a pending_payment or paid order and returns its stock.
// inputErr is a problem the HTTP layer found in the request body (nil if none).
//
// Checks run in this order: unknown order (404), already cancelled (returned
// unchanged, request body ignored), invalid input (400), not cancellable
// (409), inventory release (502 on failure). The order is only changed after
// inventory confirmed the release, so a failed release leaves it untouched.
func (s *Service) Cancel(ctx context.Context, id, reason string, inputErr error) (Order, error) {
	if _, ok := s.store.Get(id); !ok {
		return Order{}, ErrNotFound
	}
	defer s.lock(id)()
	o, ok := s.store.Get(id)
	if !ok {
		return Order{}, ErrNotFound
	}
	if o.Status == StatusCancelled {
		return o, nil
	}
	if inputErr != nil {
		return Order{}, fmt.Errorf("%w: invalid JSON body: %v", ErrValidation, inputErr)
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > MaxCancelReasonRunes {
		return Order{}, fmt.Errorf("%w: reason must be at most %d characters", ErrValidation, MaxCancelReasonRunes)
	}
	if o.Status != StatusPendingPayment && o.Status != StatusPaid {
		return Order{}, fmt.Errorf("%w: order is %s", ErrNotCancellable, o.Status)
	}
	if _, err := s.inv.Release(ctx, o.ReservationID); err != nil {
		return Order{}, mapInventoryErr(err)
	}
	now := s.now().UTC()
	if o.Status == StatusPaid {
		o.RefundCents = o.TotalCents
	}
	o.Status = StatusCancelled
	o.CancelReason = reason
	o.CancelledAt = &now
	o.UpdatedAt = now
	o.events = append(o.events, Event{Type: "cancelled", At: now})
	s.store.Put(o)
	return o, nil
}

func mapInventoryErr(err error) error {
	var ie *InventoryError
	if errors.As(err, &ie) {
		switch {
		case ie.Code == "INSUFFICIENT_STOCK":
			return fmt.Errorf("%w: %s", ErrInsufficient, ie.Message)
		case ie.Code == "UNKNOWN_SKU":
			return fmt.Errorf("%w: %s", ErrUnknownSKU, ie.Message)
		case ie.Status == http.StatusConflict:
			return fmt.Errorf("%w: inventory: %s", ErrInvalidState, ie.Message)
		}
		// Any other 4xx means the two services disagree: treat as unavailable.
		return fmt.Errorf("%w: %v", ErrInventoryUnavailable, err)
	}
	return err
}
