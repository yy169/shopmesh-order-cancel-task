package order

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"
)

// Order statuses.
const (
	StatusPendingPayment = "pending_payment"
	StatusPaid           = "paid"
	StatusShipped        = "shipped"
	StatusCancelled      = "cancelled"
)

// OrderLine is one priced line of an order.
type OrderLine struct {
	SKU            string `json:"sku"`
	Qty            int    `json:"qty"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

// Event is one entry of an order's history.
type Event struct {
	Type string    `json:"type"`
	At   time.Time `json:"at"`
}

// Order is the order aggregate.
type Order struct {
	ID            string      `json:"id"`
	CustomerID    string      `json:"customer_id"`
	Lines         []OrderLine `json:"lines"`
	TotalCents    int64       `json:"total_cents"`
	Status        string      `json:"status"`
	ReservationID string      `json:"reservation_id"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
	CancelReason  string      `json:"cancel_reason,omitempty"`
	CancelledAt   *time.Time  `json:"cancelled_at,omitempty"`
	RefundCents   int64       `json:"refund_cents"`
	events        []Event
}

func (o *Order) clone() Order {
	c := *o
	c.Lines = append([]OrderLine(nil), o.Lines...)
	c.events = append([]Event(nil), o.events...)
	if o.CancelledAt != nil {
		t := *o.CancelledAt
		c.CancelledAt = &t
	}
	return c
}

// Events returns the order's history.
func (o Order) Events() []Event { return o.events }

// CatalogEntry is a price list row.
type CatalogEntry struct {
	SKU        string `json:"sku"`
	PriceCents int64  `json:"price_cents"`
}

// LoadCatalog reads the price list.
func LoadCatalog(path string) (map[string]int64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []CatalogEntry
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	m := make(map[string]int64, len(rows))
	for _, r := range rows {
		m[r.SKU] = r.PriceCents
	}
	return m, nil
}

// Store is an in-memory order repository.
type Store struct {
	mu     sync.Mutex
	orders map[string]*Order
	seq    int
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{orders: make(map[string]*Order)} }

// NextID allocates an order id.
func (s *Store) NextID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	return fmt.Sprintf("ord-%06d", s.seq)
}

// Put inserts or replaces an order.
func (s *Store) Put(o Order) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := o.clone()
	s.orders[o.ID] = &c
}

// Get returns a copy of one order.
func (s *Store) Get(id string) (Order, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok {
		return Order{}, false
	}
	return o.clone(), true
}

// List returns orders, optionally filtered by customer, sorted by id.
func (s *Store) List(customerID string) []Order {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Order
	for _, o := range s.orders {
		if customerID == "" || o.CustomerID == customerID {
			out = append(out, o.clone())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
