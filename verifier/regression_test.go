package verifier

// Regression: behaviour the initial workspace already has and must keep.

import (
	"testing"
)

func TestR01_Health(t *testing.T) {
	expect(t, call(t, "GET", orderURL+"/healthz", nil), 200, "")
	expect(t, call(t, "GET", invURL+"/healthz", nil), 200, "")
}

func TestR02_CreateReservesStockAndPrices(t *testing.T) {
	kb0, ms0 := stock(t, "KB-ERGO-01"), stock(t, "MS-WL-02")
	o := createOrder(t, ln{"KB-ERGO-01", 2}, ln{"MS-WL-02", 1})
	if str(o["status"]) != "pending_payment" {
		t.Fatalf("status = %v", o["status"])
	}
	if num(o["total_cents"]) != 2*15900+3990 {
		t.Fatalf("total_cents = %v", o["total_cents"])
	}
	if str(o["reservation_id"]) == "" || str(o["id"]) == "" {
		t.Fatalf("missing id/reservation_id: %v", o)
	}
	kb1, ms1 := stock(t, "KB-ERGO-01"), stock(t, "MS-WL-02")
	if kb1.Reserved-kb0.Reserved != 2 || ms1.Reserved-ms0.Reserved != 1 || kb1.OnHand != kb0.OnHand {
		t.Fatalf("reservation not applied: %+v -> %+v, %+v -> %+v", kb0, kb1, ms0, ms1)
	}
	got := call(t, "GET", orderURL+"/orders/"+str(o["id"]), nil)
	expect(t, got, 200, "")
	if str(got.Body["status"]) != "pending_payment" {
		t.Fatalf("GET order: %s", got.Raw)
	}
}

func TestR03_InsufficientStockIsAllOrNothing(t *testing.T) {
	lamp, ms0 := stock(t, "LT-DESK-01"), stock(t, "MS-WL-02")
	r := call(t, "POST", orderURL+"/orders", map[string]any{
		"customer_id": newCustomer(),
		"lines":       []ln{{"MS-WL-02", 1}, {"LT-DESK-01", lamp.Available + 1}},
	})
	expect(t, r, 409, "INSUFFICIENT_STOCK")
	if ms1 := stock(t, "MS-WL-02"); ms1 != ms0 {
		t.Fatalf("partial reservation leaked: %+v -> %+v", ms0, ms1)
	}
}

func TestR04_PayCommitsStock(t *testing.T) {
	hs0 := stock(t, "HS-ANC-03")
	o := createOrder(t, ln{"HS-ANC-03", 2})
	pay(t, str(o["id"]))
	hs1 := stock(t, "HS-ANC-03")
	if hs1.OnHand != hs0.OnHand-2 || hs1.Reserved != hs0.Reserved {
		t.Fatalf("pay did not commit: %+v -> %+v", hs0, hs1)
	}
	r := call(t, "GET", orderURL+"/orders/"+str(o["id"]), nil)
	if str(r.Body["status"]) != "paid" {
		t.Fatalf("status after pay: %s", r.Raw)
	}
	expect(t, call(t, "POST", orderURL+"/orders/"+str(o["id"])+"/pay", nil), 409, "INVALID_STATE")
}

func TestR05_ShipAndEvents(t *testing.T) {
	o := createOrder(t, ln{"CB-USBC-1M", 3})
	id := str(o["id"])
	expect(t, call(t, "POST", orderURL+"/orders/"+id+"/ship", nil), 409, "INVALID_STATE")
	pay(t, id)
	r := call(t, "POST", orderURL+"/orders/"+id+"/ship", nil)
	expect(t, r, 200, "")
	if str(r.Body["status"]) != "shipped" {
		t.Fatalf("status after ship: %s", r.Raw)
	}
	ev := eventTypes(t, id)
	if len(ev) != 3 || ev[0] != "created" || ev[1] != "paid" || ev[2] != "shipped" {
		t.Fatalf("events = %v", ev)
	}
}

func TestR06_Validation(t *testing.T) {
	expect(t, call(t, "POST", orderURL+"/orders", map[string]any{"customer_id": newCustomer(), "lines": []ln{{"NOPE", 1}}}), 400, "UNKNOWN_SKU")
	expect(t, call(t, "POST", orderURL+"/orders", map[string]any{"customer_id": newCustomer(), "lines": []ln{}}), 400, "VALIDATION_ERROR")
	expect(t, call(t, "POST", orderURL+"/orders", map[string]any{"lines": []ln{{"MS-WL-02", 1}}}), 400, "VALIDATION_ERROR")
	expect(t, call(t, "POST", orderURL+"/orders", map[string]any{"customer_id": newCustomer(), "lines": []ln{{"MS-WL-02", 0}}}), 400, "VALIDATION_ERROR")
	expect(t, call(t, "POST", orderURL+"/orders", "{not json"), 400, "VALIDATION_ERROR")
	expect(t, call(t, "GET", orderURL+"/orders/ord-does-not-exist", nil), 404, "NOT_FOUND")
	expect(t, call(t, "POST", orderURL+"/orders/ord-does-not-exist/pay", nil), 404, "NOT_FOUND")
	expect(t, call(t, "GET", invURL+"/items/NOPE", nil), 404, "NOT_FOUND")
}

func TestR07_ListByCustomer(t *testing.T) {
	cust := newCustomer()
	for i := 0; i < 2; i++ {
		expect(t, call(t, "POST", orderURL+"/orders", map[string]any{"customer_id": cust, "lines": []ln{{"CB-USBC-1M", 1}}}), 201, "")
	}
	r := call(t, "GET", orderURL+"/orders?customer_id="+cust, nil)
	expect(t, r, 200, "")
	if os, _ := r.Body["orders"].([]any); len(os) != 2 {
		t.Fatalf("want 2 orders for %s: %s", cust, r.Raw)
	}
}

func TestR08_InventoryDownOnCreate(t *testing.T) {
	cust := newCustomer()
	proxyMode.Store(1)
	r := call(t, "POST", orderURL+"/orders", map[string]any{"customer_id": cust, "lines": []ln{{"CB-USBC-1M", 1}}})
	proxyMode.Store(0)
	expect(t, r, 502, "INVENTORY_UNAVAILABLE")
	l := call(t, "GET", orderURL+"/orders?customer_id="+cust, nil)
	if os, _ := l.Body["orders"].([]any); len(os) != 0 {
		t.Fatalf("failed create must not store an order: %s", l.Raw)
	}
}

// R09: inventory-svc and order-svc contract details the initial workspace
// already has. Kept here (not only in the workspace's unit tests, which a
// solver could edit) so they are always checked.
func TestR09_InventoryAndOrderContract(t *testing.T) {
	// GET /items lists every SKU with a consistent available count.
	r := call(t, "GET", invURL+"/items", nil)
	expect(t, r, 200, "")
	items, _ := r.Body["items"].([]any)
	seen := map[string]bool{}
	for _, x := range items {
		m, _ := x.(map[string]any)
		seen[str(m["sku"])] = true
		if num(m["available"]) != num(m["on_hand"])-num(m["reserved"]) {
			t.Fatalf("available != on_hand - reserved: %v", m)
		}
	}
	for _, sku := range []string{"KB-ERGO-01", "MS-WL-02", "MN-27-4K", "CB-USBC-1M", "DK-TB4", "HS-ANC-03", "LT-DESK-01"} {
		if !seen[sku] {
			t.Fatalf("GET /items is missing %s: %s", sku, r.Raw)
		}
	}

	// Reserving is idempotent per order_id; duplicate SKU lines count together.
	dk0 := stock(t, "DK-TB4")
	oid := "verifier-r09-" + newCustomer()
	body := map[string]any{"order_id": oid, "lines": []ln{{"DK-TB4", 1}, {"DK-TB4", 2}}}
	r1 := call(t, "POST", invURL+"/reservations", body)
	expect(t, r1, 201, "")
	rid := str(r1.Body["reservation_id"])
	if dk1 := stock(t, "DK-TB4"); dk1.Reserved != dk0.Reserved+3 || dk1.OnHand != dk0.OnHand {
		t.Fatalf("duplicate lines not reserved together: %+v -> %+v", dk0, dk1)
	}
	r2 := call(t, "POST", invURL+"/reservations", body)
	expect(t, r2, 200, "")
	if str(r2.Body["reservation_id"]) != rid {
		t.Fatalf("repeat reserve for the same order_id returned another reservation: %s vs %s", r2.Raw, r1.Raw)
	}
	if dk2 := stock(t, "DK-TB4"); dk2.Reserved != dk0.Reserved+3 {
		t.Fatalf("repeat reserve held stock twice: %+v -> %+v", dk0, dk2)
	}
	g := call(t, "GET", invURL+"/reservations/"+rid, nil)
	expect(t, g, 200, "")
	if str(g.Body["status"]) != "active" || str(g.Body["order_id"]) != oid {
		t.Fatalf("GET reservation: %s", g.Raw)
	}
	expect(t, call(t, "GET", invURL+"/reservations/res-does-not-exist", nil), 404, "NOT_FOUND")
	expect(t, call(t, "POST", invURL+"/reservations/"+rid+"/commit", nil), 200, "")
	dkc := stock(t, "DK-TB4")
	if dkc.OnHand != dk0.OnHand-3 || dkc.Reserved != dk0.Reserved {
		t.Fatalf("commit did not deduct the held units: %+v -> %+v", dk0, dkc)
	}
	// Committing again is a no-op (no second deduction); an unknown hold is 404.
	again := call(t, "POST", invURL+"/reservations/"+rid+"/commit", nil)
	expect(t, again, 200, "")
	if str(again.Body["status"]) != "committed" {
		t.Fatalf("repeat commit: %s", again.Raw)
	}
	if dk3 := stock(t, "DK-TB4"); dk3 != dkc {
		t.Fatalf("repeat commit deducted again: %+v -> %+v", dkc, dk3)
	}
	expect(t, call(t, "POST", invURL+"/reservations/res-does-not-exist/commit", nil), 404, "NOT_FOUND")

	// Duplicate lines whose sum exceeds what is available are refused as a whole.
	cb := stock(t, "CB-USBC-1M")
	over := call(t, "POST", invURL+"/reservations", map[string]any{"order_id": "verifier-r09-over-" + newCustomer(), "lines": []ln{{"CB-USBC-1M", cb.Available}, {"CB-USBC-1M", 1}}})
	expect(t, over, 409, "INSUFFICIENT_STOCK")
	if cb2 := stock(t, "CB-USBC-1M"); cb2 != cb {
		t.Fatalf("refused reservation changed stock: %+v -> %+v", cb, cb2)
	}

	// POST /orders rejects unknown fields.
	expect(t, call(t, "POST", orderURL+"/orders", `{"customer_id":"c-r09","lines":[{"sku":"CB-USBC-1M","qty":1}],"coupon":"FREE"}`), 400, "VALIDATION_ERROR")
}
