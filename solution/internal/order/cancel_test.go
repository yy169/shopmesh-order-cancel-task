package order

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestCancelPendingAndPaid(t *testing.T) {
	svc, inv := newTestService(t)
	ctx := context.Background()
	o, _ := svc.Create(ctx, "c1", []Line{{"A", 4}})
	o, err := svc.Cancel(ctx, o.ID, "  no longer needed ")
	if err != nil || o.Status != StatusCancelled || o.CancelReason != "no longer needed" || o.RefundCents != 0 || o.CancelledAt == nil {
		t.Fatalf("cancel pending: %+v %v", o, err)
	}
	if a, _ := inv.Item("A"); a.Reserved != 0 || a.OnHand != 10 {
		t.Fatalf("stock: %+v", a)
	}
	p, _ := svc.Create(ctx, "c1", []Line{{"A", 2}})
	svc.Pay(ctx, p.ID)
	p, err = svc.Cancel(ctx, p.ID, "")
	if err != nil || p.RefundCents != 2000 {
		t.Fatalf("cancel paid: %+v %v", p, err)
	}
	if a, _ := inv.Item("A"); a.OnHand != 10 {
		t.Fatalf("restock: %+v", a)
	}
}

func TestCancelRules(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Cancel(ctx, "missing", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	o, _ := svc.Create(ctx, "c1", []Line{{"A", 1}})
	if _, err := svc.Cancel(ctx, o.ID, strings.Repeat("x", 201)); !errors.Is(err, ErrValidation) {
		t.Fatalf("want ErrValidation, got %v", err)
	}
	svc.Pay(ctx, o.ID)
	svc.Ship(o.ID)
	if _, err := svc.Cancel(ctx, o.ID, ""); !errors.Is(err, ErrNotCancellable) {
		t.Fatalf("want ErrNotCancellable, got %v", err)
	}
}

func TestCancelConcurrentOnce(t *testing.T) {
	svc, inv := newTestService(t)
	ctx := context.Background()
	o, _ := svc.Create(ctx, "c1", []Line{{"A", 3}})
	svc.Pay(ctx, o.ID)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); svc.Cancel(ctx, o.ID, "") }()
	}
	wg.Wait()
	got, _ := svc.Get(o.ID)
	n := 0
	for _, e := range got.Events() {
		if e.Type == "cancelled" {
			n++
		}
	}
	if a, _ := inv.Item("A"); a.OnHand != 10 || n != 1 {
		t.Fatalf("stock %+v, cancelled events %d", a, n)
	}
}

func TestCancelInventoryDown(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	o, _ := svc.Create(ctx, "c1", []Line{{"A", 1}})
	svc.inv = NewInventoryClient("http://127.0.0.1:1")
	if _, err := svc.Cancel(ctx, o.ID, ""); !errors.Is(err, ErrInventoryUnavailable) {
		t.Fatalf("want ErrInventoryUnavailable, got %v", err)
	}
	if got, _ := svc.Get(o.ID); got.Status != StatusPendingPayment {
		t.Fatalf("order changed: %+v", got)
	}
}
