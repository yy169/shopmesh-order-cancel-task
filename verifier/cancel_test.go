package verifier

// Feature: order cancellation with stock release (the task).

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func cancel(t *testing.T, id string, body any) resp {
	t.Helper()
	return call(t, "POST", orderURL+"/orders/"+id+"/cancel", body)
}

func TestF01_CancelPendingReleasesHold(t *testing.T) {
	kb0, ms0 := stock(t, "KB-ERGO-01"), stock(t, "MS-WL-02")
	o := createOrder(t, ln{"KB-ERGO-01", 3}, ln{"MS-WL-02", 2})
	id := str(o["id"])
	r := cancel(t, id, map[string]any{"reason": "customer changed mind"})
	expect(t, r, 200, "")
	if str(r.Body["status"]) != "cancelled" {
		t.Fatalf("status = %v", r.Body["status"])
	}
	if str(r.Body["cancel_reason"]) != "customer changed mind" {
		t.Fatalf("cancel_reason = %v", r.Body["cancel_reason"])
	}
	if str(r.Body["cancelled_at"]) == "" {
		t.Fatalf("cancelled_at missing: %s", r.Raw)
	}
	if v, ok := r.Body["refund_cents"]; !ok || num(v) != 0 {
		t.Fatalf("refund_cents must be 0 for an unpaid order: %s", r.Raw)
	}
	if kb1, ms1 := stock(t, "KB-ERGO-01"), stock(t, "MS-WL-02"); kb1 != kb0 || ms1 != ms0 {
		t.Fatalf("stock not restored: %+v -> %+v, %+v -> %+v", kb0, kb1, ms0, ms1)
	}
	g := call(t, "GET", orderURL+"/orders/"+id, nil)
	if str(g.Body["status"]) != "cancelled" {
		t.Fatalf("GET after cancel: %s", g.Raw)
	}
	res := call(t, "GET", invURL+"/reservations/"+str(o["reservation_id"]), nil)
	expect(t, res, 200, "")
	if str(res.Body["status"]) != "released" {
		t.Fatalf("reservation status = %v", res.Body["status"])
	}
}

func TestF02_CancelPaidRestocksAndRefunds(t *testing.T) {
	mn0 := stock(t, "MN-27-4K")
	o := createOrder(t, ln{"MN-27-4K", 2})
	id := str(o["id"])
	pay(t, id)
	if mid := stock(t, "MN-27-4K"); mid.OnHand != mn0.OnHand-2 {
		t.Fatalf("pay did not deduct: %+v", mid)
	}
	r := cancel(t, id, map[string]any{"reason": "damaged in warehouse"})
	expect(t, r, 200, "")
	if num(r.Body["refund_cents"]) != num(o["total_cents"]) || num(o["total_cents"]) != 2*42900 {
		t.Fatalf("refund_cents = %v, total = %v", r.Body["refund_cents"], o["total_cents"])
	}
	if mn1 := stock(t, "MN-27-4K"); mn1 != mn0 {
		t.Fatalf("stock not restocked: %+v -> %+v", mn0, mn1)
	}
	ev := eventTypes(t, id)
	if len(ev) != 3 || ev[0] != "created" || ev[1] != "paid" || ev[2] != "cancelled" {
		t.Fatalf("events = %v", ev)
	}
}

func TestF03_ShippedIsNotCancellable(t *testing.T) {
	o := createOrder(t, ln{"CB-USBC-1M", 2})
	id := str(o["id"])
	pay(t, id)
	expect(t, call(t, "POST", orderURL+"/orders/"+id+"/ship", nil), 200, "")
	cb0 := stock(t, "CB-USBC-1M")
	expect(t, cancel(t, id, nil), 409, "ORDER_NOT_CANCELLABLE")
	if cb1 := stock(t, "CB-USBC-1M"); cb1 != cb0 {
		t.Fatalf("refused cancel changed stock: %+v -> %+v", cb0, cb1)
	}
	g := call(t, "GET", orderURL+"/orders/"+id, nil)
	if str(g.Body["status"]) != "shipped" {
		t.Fatalf("refused cancel changed order: %s", g.Raw)
	}
	if n := count(eventTypes(t, id), "cancelled"); n != 0 {
		t.Fatalf("refused cancel recorded an event")
	}
}

func TestF04_CancelIsIdempotent(t *testing.T) {
	ms0 := stock(t, "MS-WL-02")
	o := createOrder(t, ln{"MS-WL-02", 4})
	id := str(o["id"])
	pay(t, id)
	r1 := cancel(t, id, map[string]any{"reason": "first"})
	expect(t, r1, 200, "")
	r2 := cancel(t, id, map[string]any{"reason": "second"})
	expect(t, r2, 200, "")
	if str(r2.Body["status"]) != "cancelled" || str(r2.Body["cancelled_at"]) != str(r1.Body["cancelled_at"]) || str(r2.Body["cancel_reason"]) != "first" {
		t.Fatalf("repeat cancel must return the order unchanged:\n%s\n%s", r1.Raw, r2.Raw)
	}
	if ms1 := stock(t, "MS-WL-02"); ms1 != ms0 {
		t.Fatalf("stock returned more than once: %+v -> %+v", ms0, ms1)
	}
	if n := count(eventTypes(t, id), "cancelled"); n != 1 {
		t.Fatalf("want exactly 1 cancelled event, got %d", n)
	}
}

func TestF05_ConcurrentCancelsReturnStockOnce(t *testing.T) {
	for _, paid := range []bool{false, true} {
		kb0 := stock(t, "KB-ERGO-01")
		o := createOrder(t, ln{"KB-ERGO-01", 5})
		id := str(o["id"])
		if paid {
			pay(t, id)
		}
		var wg sync.WaitGroup
		codes := make([]int, 25)
		for i := range codes {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				codes[i] = cancel(t, id, nil).Status
			}(i)
		}
		wg.Wait()
		for i, c := range codes {
			if c != 200 {
				t.Fatalf("paid=%v: concurrent cancel #%d got HTTP %d", paid, i, c)
			}
		}
		if kb1 := stock(t, "KB-ERGO-01"); kb1 != kb0 {
			t.Fatalf("paid=%v: stock wrong after concurrent cancels: %+v -> %+v", paid, kb0, kb1)
		}
		if n := count(eventTypes(t, id), "cancelled"); n != 1 {
			t.Fatalf("paid=%v: want exactly 1 cancelled event, got %d", paid, n)
		}
	}
}

func TestF06_CancelledOrderIsTerminal(t *testing.T) {
	lamp0 := stock(t, "LT-DESK-01")
	o := createOrder(t, ln{"LT-DESK-01", lamp0.Available})
	id := str(o["id"])
	expect(t, cancel(t, id, nil), 200, "")
	expect(t, call(t, "POST", orderURL+"/orders/"+id+"/pay", nil), 409, "INVALID_STATE")
	expect(t, call(t, "POST", orderURL+"/orders/"+id+"/ship", nil), 409, "INVALID_STATE")
	// The released stock is really available again.
	o2 := createOrder(t, ln{"LT-DESK-01", lamp0.Available})
	expect(t, cancel(t, str(o2["id"]), nil), 200, "")
	if lamp1 := stock(t, "LT-DESK-01"); lamp1 != lamp0 {
		t.Fatalf("stock wrong: %+v -> %+v", lamp0, lamp1)
	}
}

func TestF07_CancelValidation(t *testing.T) {
	expect(t, cancel(t, "ord-does-not-exist", nil), 404, "NOT_FOUND")

	o := createOrder(t, ln{"CB-USBC-1M", 1})
	id := str(o["id"])
	cb0 := stock(t, "CB-USBC-1M")
	expect(t, cancel(t, id, map[string]any{"reason": strings.Repeat("x", 201)}), 400, "VALIDATION_ERROR")
	expect(t, cancel(t, id, "{bad json"), 400, "VALIDATION_ERROR")
	g := call(t, "GET", orderURL+"/orders/"+id, nil)
	if str(g.Body["status"]) != "pending_payment" {
		t.Fatalf("invalid cancel changed order: %s", g.Raw)
	}
	if cb1 := stock(t, "CB-USBC-1M"); cb1 != cb0 {
		t.Fatalf("invalid cancel changed stock")
	}
	// 200 characters is the limit, counted in characters, not bytes.
	r := cancel(t, id, map[string]any{"reason": strings.Repeat("退", 200)})
	expect(t, r, 200, "")

	// An empty body is allowed: the reason is optional.
	o2 := createOrder(t, ln{"CB-USBC-1M", 1})
	r2 := cancel(t, str(o2["id"]), nil)
	expect(t, r2, 200, "")
	if str(r2.Body["status"]) != "cancelled" {
		t.Fatalf("cancel without body: %s", r2.Raw)
	}
}

func TestF08_InventoryOutageLeavesOrderUntouched(t *testing.T) {
	for _, mode := range []int32{1, 2} {
		hs0 := stock(t, "HS-ANC-03")
		o := createOrder(t, ln{"HS-ANC-03", 1})
		id := str(o["id"])
		proxyMode.Store(mode)
		r := cancel(t, id, map[string]any{"reason": "outage"})
		proxyMode.Store(0)
		expect(t, r, 502, "INVENTORY_UNAVAILABLE")
		g := call(t, "GET", orderURL+"/orders/"+id, nil)
		if str(g.Body["status"]) != "pending_payment" {
			t.Fatalf("mode %d: order changed although inventory failed: %s", mode, g.Raw)
		}
		if n := count(eventTypes(t, id), "cancelled"); n != 0 {
			t.Fatalf("mode %d: cancelled event recorded although inventory failed", mode)
		}
		// Retrying after the outage works and returns stock exactly once.
		expect(t, cancel(t, id, nil), 200, "")
		if hs1 := stock(t, "HS-ANC-03"); hs1 != hs0 {
			t.Fatalf("mode %d: stock wrong after retry: %+v -> %+v", mode, hs0, hs1)
		}
	}
}

func TestF09_InventoryReleaseEndpoint(t *testing.T) {
	cb0 := stock(t, "CB-USBC-1M")
	// active -> released
	r := call(t, "POST", invURL+"/reservations", map[string]any{"order_id": "verifier-ext-1", "lines": []ln{{"CB-USBC-1M", 7}}})
	expect(t, r, 201, "")
	rid := str(r.Body["reservation_id"])
	for i := 0; i < 3; i++ {
		rr := call(t, "POST", invURL+"/reservations/"+rid+"/release", nil)
		expect(t, rr, 200, "")
		if str(rr.Body["status"]) != "released" {
			t.Fatalf("release #%d: %s", i, rr.Raw)
		}
	}
	if cb1 := stock(t, "CB-USBC-1M"); cb1 != cb0 {
		t.Fatalf("active release wrong: %+v -> %+v", cb0, cb1)
	}
	expect(t, call(t, "POST", invURL+"/reservations/"+rid+"/commit", nil), 409, "INVALID_STATE")
	if cb1 := stock(t, "CB-USBC-1M"); cb1 != cb0 {
		t.Fatalf("commit after release changed stock")
	}
	// committed -> released restocks on_hand
	r = call(t, "POST", invURL+"/reservations", map[string]any{"order_id": "verifier-ext-2", "lines": []ln{{"CB-USBC-1M", 4}}})
	rid2 := str(r.Body["reservation_id"])
	expect(t, call(t, "POST", invURL+"/reservations/"+rid2+"/commit", nil), 200, "")
	expect(t, call(t, "POST", invURL+"/reservations/"+rid2+"/release", nil), 200, "")
	expect(t, call(t, "POST", invURL+"/reservations/"+rid2+"/release", nil), 200, "")
	if cb1 := stock(t, "CB-USBC-1M"); cb1 != cb0 {
		t.Fatalf("committed release wrong: %+v -> %+v", cb0, cb1)
	}
	expect(t, call(t, "POST", invURL+"/reservations/res-nope/release", nil), 404, "NOT_FOUND")
}

func TestF10_PayAndCancelRaceStaysConsistent(t *testing.T) {
	proxyDelayMS.Store(40)
	defer proxyDelayMS.Store(0)
	for round := 0; round < 4; round++ {
		ms0 := stock(t, "MS-WL-02")
		o := createOrder(t, ln{"MS-WL-02", 3})
		id := str(o["id"])
		total := num(o["total_cents"])
		var wg sync.WaitGroup
		var payRes, cancelRes resp
		wg.Add(2)
		go func() { defer wg.Done(); payRes = call(t, "POST", orderURL+"/orders/"+id+"/pay", nil) }()
		go func() {
			defer wg.Done()
			// round 0/1: pay starts first; round 2/3: cancel starts first
			if round < 2 {
				time.Sleep(10 * time.Millisecond)
			}
			cancelRes = cancel(t, id, nil)
		}()
		if round >= 2 {
			time.Sleep(10 * time.Millisecond)
		}
		wg.Wait()
		if cancelRes.Status != 200 {
			t.Fatalf("round %d: cancel got HTTP %d: %s", round, cancelRes.Status, cancelRes.Raw)
		}
		if payRes.Status != 200 && payRes.Status != 409 {
			t.Fatalf("round %d: pay got HTTP %d: %s", round, payRes.Status, payRes.Raw)
		}
		g := call(t, "GET", orderURL+"/orders/"+id, nil)
		if str(g.Body["status"]) != "cancelled" {
			t.Fatalf("round %d: final status %v", round, g.Body["status"])
		}
		// A payment that succeeded must be refunded; one that failed must not be.
		wantRefund := 0
		if payRes.Status == 200 {
			wantRefund = total
		}
		if num(g.Body["refund_cents"]) != wantRefund {
			t.Fatalf("round %d: pay HTTP %d but refund_cents=%v (total %d)", round, payRes.Status, g.Body["refund_cents"], total)
		}
		if ms1 := stock(t, "MS-WL-02"); ms1 != ms0 {
			t.Fatalf("round %d: stock wrong: %+v -> %+v", round, ms0, ms1)
		}
	}
}

func TestF11_CancelInputRulesAndPrecedence(t *testing.T) {
	long := strings.Repeat("x", 201)
	// An unknown order is 404 whatever the body says.
	expect(t, cancel(t, "ord-does-not-exist", map[string]any{"reason": long}), 404, "NOT_FOUND")
	expect(t, cancel(t, "ord-does-not-exist", "{bad json"), 404, "NOT_FOUND")

	// An already cancelled order is returned unchanged whatever the body says.
	o := createOrder(t, ln{"CB-USBC-1M", 1})
	id := str(o["id"])
	first := cancel(t, id, map[string]any{"reason": "first"})
	expect(t, first, 200, "")
	for _, body := range []any{map[string]any{"reason": long}, "{bad json"} {
		again := cancel(t, id, body)
		expect(t, again, 200, "")
		if str(again.Body["cancel_reason"]) != "first" || str(again.Body["cancelled_at"]) != str(first.Body["cancelled_at"]) {
			t.Fatalf("cancelled order changed: %s", again.Raw)
		}
	}

	// The reason is trimmed, and its length is counted after trimming.
	o2 := createOrder(t, ln{"CB-USBC-1M", 1})
	r := cancel(t, str(o2["id"]), map[string]any{"reason": "  " + strings.Repeat("y", 200) + "\t "})
	expect(t, r, 200, "")
	if str(r.Body["cancel_reason"]) != strings.Repeat("y", 200) {
		t.Fatalf("cancel_reason not trimmed: %q", r.Body["cancel_reason"])
	}

	// Unknown fields are ignored; data after the JSON object is rejected.
	o3 := createOrder(t, ln{"CB-USBC-1M", 1})
	expect(t, cancel(t, str(o3["id"]), `{"reason":"x"} trailing`), 400, "VALIDATION_ERROR")
	expect(t, cancel(t, str(o3["id"]), `{"reason":"x","source":"app"}`), 200, "")
}
