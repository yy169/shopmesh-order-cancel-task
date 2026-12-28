package order

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/yy169/shopmesh/internal/inventory"
)

func newTestService(t *testing.T) (*Service, *inventory.Store) {
	t.Helper()
	inv := inventory.NewStore([]inventory.Item{{SKU: "A", Name: "a", OnHand: 10}, {SKU: "B", Name: "b", OnHand: 1}})
	srv := httptest.NewServer(inventory.Handler(inv))
	t.Cleanup(srv.Close)
	svc := NewService(NewStore(), NewInventoryClient(srv.URL), map[string]int64{"A": 1000, "B": 250})
	return svc, inv
}

func TestCreatePayShip(t *testing.T) {
	svc, inv := newTestService(t)
	ctx := context.Background()
	o, err := svc.Create(ctx, "c1", []Line{{"A", 2}, {"B", 1}})
	if err != nil {
		t.Fatal(err)
	}
	if o.Status != StatusPendingPayment || o.TotalCents != 2250 || o.ReservationID == "" {
		t.Fatalf("unexpected order: %+v", o)
	}
	if a, _ := inv.Item("A"); a.Reserved != 2 {
		t.Fatalf("stock not reserved: %+v", a)
	}
	if o, err = svc.Pay(ctx, o.ID); err != nil || o.Status != StatusPaid {
		t.Fatalf("pay: %+v %v", o, err)
	}
	if a, _ := inv.Item("A"); a.OnHand != 8 || a.Reserved != 0 {
		t.Fatalf("stock not committed: %+v", a)
	}
	if _, err = svc.Pay(ctx, o.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("second pay: want ErrInvalidState, got %v", err)
	}
	if o, err = svc.Ship(o.ID); err != nil || o.Status != StatusShipped {
		t.Fatalf("ship: %+v %v", o, err)
	}
	var types []string
	for _, e := range o.Events() {
		types = append(types, e.Type)
	}
	if len(types) != 3 || types[0] != "created" || types[1] != "paid" || types[2] != "shipped" {
		t.Fatalf("events: %v", types)
	}
}

func TestCreateErrors(t *testing.T) {
	svc, inv := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Create(ctx, "c1", []Line{{"B", 2}}); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("want ErrInsufficient, got %v", err)
	}
	if _, err := svc.Create(ctx, "c1", []Line{{"X", 1}}); !errors.Is(err, ErrUnknownSKU) {
		t.Fatalf("want ErrUnknownSKU, got %v", err)
	}
	if _, err := svc.Create(ctx, " ", []Line{{"A", 1}}); !errors.Is(err, ErrValidation) {
		t.Fatalf("want ErrValidation, got %v", err)
	}
	if b, _ := inv.Item("B"); b.Reserved != 0 {
		t.Fatalf("failed create leaked a reservation: %+v", b)
	}
	if len(svc.List("")) != 0 {
		t.Fatal("failed creates must not store orders")
	}
}

func TestInventoryDownOnCreate(t *testing.T) {
	svc := NewService(NewStore(), NewInventoryClient("http://127.0.0.1:1"), map[string]int64{"A": 1})
	if _, err := svc.Create(context.Background(), "c1", []Line{{"A", 1}}); !errors.Is(err, ErrInventoryUnavailable) {
		t.Fatalf("want ErrInventoryUnavailable, got %v", err)
	}
}
