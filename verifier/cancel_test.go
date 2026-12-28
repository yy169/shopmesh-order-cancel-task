package verifier

// Feature: order cancellation with stock release (the task).

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func cancel(t *testing.T, id string, body any) resp {
	t.Helper()
	return call(t, "POST", orderURL+"/orders/"+id+"/cancel", body)
}

func getOrder(t *testing.T, id string) resp {
	t.Helper()
	g := call(t, "GET", orderURL+"/orders/"+id, nil)
	expect(t, g, 200, "")
	return g
}

// snapshot is the part of an order the cancel feature may change.
type snapshot struct {
	Status, CancelReason, CancelledAt, UpdatedAt string
	RefundCents                                  int
	HasRefund                                    bool
}

func snap(body map[string]any) snapshot {
	_, has := body["refund_cents"]
	return snapshot{str(body["status"]), str(body["cancel_reason"]), str(body["cancelled_at"]), str(body["updated_at"]), num(body["refund_cents"]), has}
}

func sameOrder(t *testing.T, what string, before, after map[string]any) {
	t.Helper()
	if b, a := snap(before), snap(after); b != a {
		t.Fatalf("%s: order changed:\nbefore %+v\nafter  %+v", what, b, a)
	}
}

// mustRFC3339 checks cancelled_at is present and an RFC 3339 timestamp.
func mustRFC3339(t *testing.T, r resp) {
	t.Helper()
	s := str(r.Body["cancelled_at"])
	if s == "" {
		t.Fatalf("cancelled_at missing: %s", r.Raw)
	}
	if _, err := time.Parse(time.RFC3339, s); err != nil {
		t.Fatalf("cancelled_at %q is not RFC 3339: %v", s, err)
	}
}

// mustEvents checks the order's event stream is exactly want, and that the
// cancelled event carries a non-zero RFC 3339 timestamp.
func mustEvents(t *testing.T, id string, want ...string) {
	t.Helper()
	evs := events(t, id)
	var got []string
	for _, e := range evs {
		got = append(got, e.Type)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("events = %v, want %v", got, want)
	}
	for _, e := range evs {
		if e.Type != "cancelled" {
			continue
		}
		ts, err := time.Parse(time.RFC3339, e.At)
		if err != nil || ts.IsZero() {
			t.Fatalf("cancelled event at = %q: want a non-zero RFC 3339 time (err %v)", e.At, err)
		}
	}
}

// dropNextAnswer makes the proxy forward the next request whose path ends with
// suffix to inventory-svc and then drop the answer, once (see proxyDropOnce).
func dropNextAnswer(suffix string) { proxyDropOnce.Store(&suffix) }

// dropWasUsed reports whether the one-shot drop was consumed, and clears it.
func dropWasUsed() bool { return proxyDropOnce.Swap(nil) == nil }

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
	mustRFC3339(t, r)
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
	mustEvents(t, id, "created", "cancelled")
}

func TestF02_CancelPaidRestocksAndRefunds(t *testing.T) {
	mn0 := stock(t, "MN-27-4K")
	// Two lines of the same SKU: inventory-svc holds them together (2 units).
	o := createOrder(t, ln{"MN-27-4K", 1}, ln{"MN-27-4K", 1})
	id := str(o["id"])
	pay(t, id)
	if mid := stock(t, "MN-27-4K"); mid.OnHand != mn0.OnHand-2 {
		t.Fatalf("pay did not deduct: %+v", mid)
	}
	r := cancel(t, id, map[string]any{"reason": "damaged in warehouse"})
	expect(t, r, 200, "")
	if str(r.Body["status"]) != "cancelled" || str(r.Body["cancel_reason"]) != "damaged in warehouse" {
		t.Fatalf("cancel paid: %s", r.Raw)
	}
	mustRFC3339(t, r)
	if num(r.Body["refund_cents"]) != num(o["total_cents"]) || num(o["total_cents"]) != 2*42900 {
		t.Fatalf("refund_cents = %v, total = %v", r.Body["refund_cents"], o["total_cents"])
	}
	if mn1 := stock(t, "MN-27-4K"); mn1 != mn0 {
		t.Fatalf("stock not restocked: %+v -> %+v", mn0, mn1)
	}
	res := call(t, "GET", invURL+"/reservations/"+str(o["reservation_id"]), nil)
	expect(t, res, 200, "")
	if str(res.Body["status"]) != "released" {
		t.Fatalf("reservation status = %v", res.Body["status"])
	}
	mustEvents(t, id, "created", "paid", "cancelled")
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
	mustRFC3339(t, r1)
	if num(r1.Body["refund_cents"]) != num(o["total_cents"]) {
		t.Fatalf("first cancel of a paid order must refund the total: %s", r1.Raw)
	}
	r2 := cancel(t, id, map[string]any{"reason": "second"})
	expect(t, r2, 200, "")
	if str(r2.Body["status"]) != "cancelled" || str(r2.Body["cancel_reason"]) != "first" {
		t.Fatalf("repeat cancel must return the order unchanged:\n%s\n%s", r1.Raw, r2.Raw)
	}
	sameOrder(t, "repeat cancel", r1.Body, r2.Body)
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
		errs := make([]error, 25)
		for i := range codes {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				r, err := do("POST", orderURL+"/orders/"+id+"/cancel", nil)
				codes[i], errs[i] = r.Status, err
			}(i)
		}
		wg.Wait()
		for i, c := range codes {
			if errs[i] != nil {
				t.Fatalf("paid=%v: concurrent cancel #%d: %v", paid, i, errs[i])
			}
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
	for _, paid := range []bool{false, true} {
		for _, mode := range []int32{1, 2} {
			hs0 := stock(t, "HS-ANC-03")
			o := createOrder(t, ln{"HS-ANC-03", 1})
			id := str(o["id"])
			if paid {
				pay(t, id)
			}
			before := getOrder(t, id)
			mid := stock(t, "HS-ANC-03")
			proxyMode.Store(mode)
			r := cancel(t, id, map[string]any{"reason": "outage"})
			proxyMode.Store(0)
			expect(t, r, 502, "INVENTORY_UNAVAILABLE")
			sameOrder(t, fmt.Sprintf("paid=%v mode %d: inventory failed", paid, mode), before.Body, getOrder(t, id).Body)
			if n := count(eventTypes(t, id), "cancelled"); n != 0 {
				t.Fatalf("paid=%v mode %d: cancelled event recorded although inventory failed", paid, mode)
			}
			if s := stock(t, "HS-ANC-03"); s != mid {
				t.Fatalf("paid=%v mode %d: stock changed although inventory failed: %+v -> %+v", paid, mode, mid, s)
			}
			// Retrying after the outage works and returns stock exactly once.
			rr := cancel(t, id, nil)
			expect(t, rr, 200, "")
			if want := map[bool]int{false: 0, true: num(o["total_cents"])}[paid]; num(rr.Body["refund_cents"]) != want {
				t.Fatalf("paid=%v mode %d: refund_cents after retry = %v, want %d", paid, mode, rr.Body["refund_cents"], want)
			}
			if hs1 := stock(t, "HS-ANC-03"); hs1 != hs0 {
				t.Fatalf("paid=%v mode %d: stock wrong after retry: %+v -> %+v", paid, mode, hs0, hs1)
			}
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
		if str(rr.Body["status"]) != "released" || str(rr.Body["reservation_id"]) != rid {
			t.Fatalf("release #%d must return reservation_id %q and status released: %s", i, rid, rr.Raw)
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
	for i := 0; i < 2; i++ {
		rr := call(t, "POST", invURL+"/reservations/"+rid2+"/release", nil)
		expect(t, rr, 200, "")
		if str(rr.Body["status"]) != "released" || str(rr.Body["reservation_id"]) != rid2 {
			t.Fatalf("release of committed #%d: %s", i, rr.Raw)
		}
	}
	if cb1 := stock(t, "CB-USBC-1M"); cb1 != cb0 {
		t.Fatalf("committed release wrong: %+v -> %+v", cb0, cb1)
	}
	expect(t, call(t, "POST", invURL+"/reservations/res-nope/release", nil), 404, "NOT_FOUND")
}

func TestF10_PayAndCancelRaceStaysConsistent(t *testing.T) {
	type result struct {
		r   resp
		err error
	}
	for round := 0; round < 4; round++ {
		// Even rounds: pay's commit reaches inventory-svc first, then cancel is sent.
		// Odd rounds: cancel's release reaches inventory-svc first, then pay is sent.
		// The first call is held in the proxy (already applied by inventory-svc,
		// answer not yet returned to order-svc) while the second one is sent.
		payFirst := round%2 == 0
		ms0 := stock(t, "MS-WL-02")
		o := createOrder(t, ln{"MS-WL-02", 3})
		id := str(o["id"])
		total := num(o["total_cents"])
		h := newHold("/release")
		if payFirst {
			h = newHold("/commit")
		}
		proxyHold.Store(h)
		payCh, cancelCh := make(chan result, 1), make(chan result, 1)
		send := func(path string, ch chan result) {
			go func() {
				r, err := do("POST", orderURL+"/orders/"+id+path, nil)
				ch <- result{r, err}
			}()
		}
		first, second := func() { send("/pay", payCh) }, func() { send("/cancel", cancelCh) }
		if !payFirst {
			first, second = second, first
		}
		first()
		select {
		case <-h.arrived:
		case <-time.After(5 * time.Second):
			proxyHold.Store(nil)
			close(h.release)
			t.Fatalf("round %d (payFirst=%v): the first call never reached inventory-svc", round, payFirst)
		}
		second()
		// Leave the second call time to reach order-svc while the first is held.
		time.Sleep(200 * time.Millisecond)
		proxyHold.Store(nil)
		close(h.release)
		pr, cr := <-payCh, <-cancelCh
		if pr.err != nil || cr.err != nil {
			t.Fatalf("round %d: transport error: pay=%v cancel=%v", round, pr.err, cr.err)
		}
		payRes, cancelRes := pr.r, cr.r
		if cancelRes.Status != 200 {
			t.Fatalf("round %d: cancel got HTTP %d: %s", round, cancelRes.Status, cancelRes.Raw)
		}
		if payRes.Status != 200 && payRes.Status != 409 {
			t.Fatalf("round %d: pay got HTTP %d: %s", round, payRes.Status, payRes.Raw)
		}
		g := getOrder(t, id)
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

func TestF12_ValidationBeforeNotCancellableBeforeInventory(t *testing.T) {
	o := createOrder(t, ln{"CB-USBC-1M", 2})
	id := str(o["id"])
	pay(t, id)
	expect(t, call(t, "POST", orderURL+"/orders/"+id+"/ship", nil), 200, "")
	before := getOrder(t, id)
	cb0 := stock(t, "CB-USBC-1M")
	// 3 before 4: a bad body on a shipped order is 400, not 409.
	for _, body := range []any{"{bad json", map[string]any{"reason": strings.Repeat("x", 201)}, "[]", `{"reason":123}`} {
		expect(t, cancel(t, id, body), 400, "VALIDATION_ERROR")
	}
	// 4 before 5: a shipped order is 409 even while inventory-svc is down.
	for _, mode := range []int32{1, 2} {
		proxyMode.Store(mode)
		r := cancel(t, id, nil)
		proxyMode.Store(0)
		expect(t, r, 409, "ORDER_NOT_CANCELLABLE")
	}
	sameOrder(t, "refused cancel of a shipped order", before.Body, getOrder(t, id).Body)
	if cb1 := stock(t, "CB-USBC-1M"); cb1 != cb0 {
		t.Fatalf("refused cancel changed stock: %+v -> %+v", cb0, cb1)
	}
	if n := count(eventTypes(t, id), "cancelled"); n != 0 {
		t.Fatalf("refused cancel recorded an event")
	}
}

func TestF13_AlreadyCancelledIgnoresInventoryOutage(t *testing.T) {
	for _, paid := range []bool{false, true} {
		o := createOrder(t, ln{"KB-ERGO-01", 1})
		id := str(o["id"])
		if paid {
			pay(t, id)
		}
		first := cancel(t, id, map[string]any{"reason": "first"})
		expect(t, first, 200, "")
		kb := stock(t, "KB-ERGO-01")
		// 2 before 5: an already cancelled order is returned unchanged without
		// needing inventory-svc.
		for _, mode := range []int32{1, 2} {
			proxyMode.Store(mode)
			again := cancel(t, id, map[string]any{"reason": "again"})
			proxyMode.Store(0)
			expect(t, again, 200, "")
			sameOrder(t, fmt.Sprintf("paid=%v mode %d: repeat cancel during outage", paid, mode), first.Body, again.Body)
		}
		if k := stock(t, "KB-ERGO-01"); k != kb {
			t.Fatalf("paid=%v: stock changed: %+v -> %+v", paid, kb, k)
		}
		if n := count(eventTypes(t, id), "cancelled"); n != 1 {
			t.Fatalf("paid=%v: want exactly 1 cancelled event, got %d", paid, n)
		}
	}
}

func TestF14_PayAnswerLostAfterCommit(t *testing.T) {
	dk0 := stock(t, "DK-TB4")
	o := createOrder(t, ln{"DK-TB4", 2})
	id := str(o["id"])
	total := num(o["total_cents"])
	// inventory-svc commits the reservation, but order-svc never gets the answer
	// to that first commit. The drop is one-shot: if the implementation retries,
	// the retry is answered normally.
	dropNextAnswer("/commit")
	pr := call(t, "POST", orderURL+"/orders/"+id+"/pay", nil)
	if !dropWasUsed() {
		t.Fatalf("setup: pay never called POST /reservations/{id}/commit: %s", pr.Raw)
	}
	res := call(t, "GET", invURL+"/reservations/"+str(o["reservation_id"]), nil)
	if str(res.Body["status"]) != "committed" {
		t.Fatalf("setup: reservation should be committed by inventory-svc: %s", res.Raw)
	}
	// Either answer is acceptable (an implementation may retry and succeed),
	// but the order must agree with it.
	wantStatus, wantRefund := "", 0
	switch pr.Status {
	case 200:
		wantStatus, wantRefund = "paid", total
	case 502:
		wantStatus = "pending_payment"
	default:
		t.Fatalf("pay with a lost inventory answer: want 200 or 502, got %d: %s", pr.Status, pr.Raw)
	}
	if g := getOrder(t, id); str(g.Body["status"]) != wantStatus {
		t.Fatalf("pay HTTP %d but order is %v", pr.Status, g.Body["status"])
	}
	r := cancel(t, id, nil)
	expect(t, r, 200, "")
	if num(r.Body["refund_cents"]) != wantRefund {
		t.Fatalf("pay HTTP %d: refund_cents = %v, want %d", pr.Status, r.Body["refund_cents"], wantRefund)
	}
	// Stock follows what inventory-svc really did: the committed units come back once.
	if dk1 := stock(t, "DK-TB4"); dk1 != dk0 {
		t.Fatalf("stock wrong: %+v -> %+v", dk0, dk1)
	}
	expect(t, cancel(t, id, nil), 200, "")
	if dk1 := stock(t, "DK-TB4"); dk1 != dk0 {
		t.Fatalf("stock wrong after repeat cancel: %+v -> %+v", dk0, dk1)
	}
}

func TestF15_InventoryTimeout(t *testing.T) {
	hs0 := stock(t, "HS-ANC-03")
	o := createOrder(t, ln{"HS-ANC-03", 1})
	id := str(o["id"])
	before := getOrder(t, id)
	// inventory-svc answers after 5 s; TASK.md requires giving up within 3 s.
	proxyDelayMS.Store(5000)
	start := time.Now()
	r, err := do("POST", orderURL+"/orders/"+id+"/cancel", nil)
	took := time.Since(start)
	proxyDelayMS.Store(0)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, r, 502, "INVENTORY_UNAVAILABLE")
	if took > 4500*time.Millisecond {
		t.Fatalf("cancel took %v with a 5 s inventory delay; the inventory call timeout must be <= 3 s", took)
	}
	sameOrder(t, "inventory timed out", before.Body, getOrder(t, id).Body)
	if n := count(eventTypes(t, id), "cancelled"); n != 0 {
		t.Fatalf("cancelled event recorded although inventory timed out")
	}
	expect(t, cancel(t, id, nil), 200, "")
	if hs1 := stock(t, "HS-ANC-03"); hs1 != hs0 {
		t.Fatalf("stock wrong after retry: %+v -> %+v", hs0, hs1)
	}
}

func TestF16_CancelBodyMustBeJSONObject(t *testing.T) {
	o := createOrder(t, ln{"CB-USBC-1M", 1})
	id := str(o["id"])
	before := getOrder(t, id)
	cb0 := stock(t, "CB-USBC-1M")
	for _, body := range []string{"null", "true", "[]", `"changed mind"`, "123", `{"reason":123}`, `{"reason":["a"]}`,
		`{"reason":{}}`, `{"reason":true}`, `{"reason":"a"}{"reason":"b"}`} {
		r := cancel(t, id, body)
		if r.Status != 400 || r.errCode() != "VALIDATION_ERROR" {
			t.Fatalf("body %s: want 400 VALIDATION_ERROR, got %d: %s", body, r.Status, r.Raw)
		}
	}
	// Length is counted in Unicode code points: "e\u0301" is 2 code points (1 visible character).
	expect(t, cancel(t, id, map[string]any{"reason": strings.Repeat("e\u0301", 101)}), 400, "VALIDATION_ERROR")
	sameOrder(t, "invalid body", before.Body, getOrder(t, id).Body)
	if cb1 := stock(t, "CB-USBC-1M"); cb1 != cb0 {
		t.Fatalf("invalid cancel changed stock")
	}
	// "reason": null is the same as no reason.
	r := cancel(t, id, `{"reason":null}`)
	expect(t, r, 200, "")
	if str(r.Body["status"]) != "cancelled" || str(r.Body["cancel_reason"]) != "" {
		t.Fatalf(`cancel with "reason": null: %s`, r.Raw)
	}
	// An already cancelled order is returned unchanged whatever the body is.
	again := cancel(t, id, "null")
	expect(t, again, 200, "")
	sameOrder(t, "repeat cancel with a null body", r.Body, again.Body)

	o2 := createOrder(t, ln{"CB-USBC-1M", 1})
	r2 := cancel(t, str(o2["id"]), map[string]any{"reason": strings.Repeat("e\u0301", 100)})
	expect(t, r2, 200, "")

	// A whitespace-only reason is trimmed to "".
	o3 := createOrder(t, ln{"CB-USBC-1M", 1})
	r3 := cancel(t, str(o3["id"]), `{"reason":"   "}`)
	expect(t, r3, 200, "")
	if str(r3.Body["status"]) != "cancelled" || str(r3.Body["cancel_reason"]) != "" {
		t.Fatalf(`cancel with a whitespace-only reason: %s`, r3.Raw)
	}
}

func TestF17_CancelResultIsStored(t *testing.T) {
	for _, paid := range []bool{false, true} {
		o := createOrder(t, ln{"KB-ERGO-01", 1})
		id := str(o["id"])
		if paid {
			pay(t, id)
		}
		r := cancel(t, id, map[string]any{"reason": "stored"})
		expect(t, r, 200, "")
		sameOrder(t, fmt.Sprintf("paid=%v: GET /orders/{id} after cancel", paid), r.Body, getOrder(t, id).Body)
		l := call(t, "GET", orderURL+"/orders?customer_id="+str(o["customer_id"]), nil)
		expect(t, l, 200, "")
		os, _ := l.Body["orders"].([]any)
		if len(os) != 1 {
			t.Fatalf("list: %s", l.Raw)
		}
		m, _ := os[0].(map[string]any)
		sameOrder(t, fmt.Sprintf("paid=%v: GET /orders?customer_id after cancel", paid), r.Body, m)
	}
}

func TestF18_ConcurrentInventoryRelease(t *testing.T) {
	const n = 20
	reserve := func(qty int) string {
		t.Helper()
		r := call(t, "POST", invURL+"/reservations", map[string]any{"order_id": "verifier-f18-" + newCustomer(), "lines": []ln{{"KB-ERGO-01", qty}, {"DK-TB4", 1}}})
		expect(t, r, 201, "")
		return str(r.Body["reservation_id"])
	}
	// 20 parallel releases of one hold, directly against inventory-svc: all 200,
	// stock returned exactly once. Several rounds, active and committed holds.
	for round := 0; round < 6; round++ {
		committed := round%2 == 1
		kb0, dk0 := stock(t, "KB-ERGO-01"), stock(t, "DK-TB4")
		rid := reserve(2)
		if committed {
			expect(t, call(t, "POST", invURL+"/reservations/"+rid+"/commit", nil), 200, "")
		}
		var wg sync.WaitGroup
		rs := make([]resp, n)
		errs := make([]error, n)
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				rs[i], errs[i] = do("POST", invURL+"/reservations/"+rid+"/release", nil)
			}(i)
		}
		close(start)
		wg.Wait()
		for i := range rs {
			if errs[i] != nil {
				t.Fatalf("round %d (committed=%v): release #%d: %v", round, committed, i, errs[i])
			}
			if rs[i].Status != 200 || str(rs[i].Body["status"]) != "released" || str(rs[i].Body["reservation_id"]) != rid {
				t.Fatalf("round %d (committed=%v): release #%d: want 200 with reservation_id %q and status released, got %d: %s", round, committed, i, rid, rs[i].Status, rs[i].Raw)
			}
		}
		if kb1, dk1 := stock(t, "KB-ERGO-01"), stock(t, "DK-TB4"); kb1 != kb0 || dk1 != dk0 {
			t.Fatalf("round %d (committed=%v): stock not returned exactly once: %+v -> %+v, %+v -> %+v", round, committed, kb0, kb1, dk0, dk1)
		}
	}
	// commit and release of the same active hold at the same time: no 5xx, the
	// hold ends released, and stock is back where it started (never negative).
	for round := 0; round < 10; round++ {
		kb0, dk0 := stock(t, "KB-ERGO-01"), stock(t, "DK-TB4")
		rid := reserve(1)
		var wg sync.WaitGroup
		var cr, rr resp
		var cerr, rerr error
		start := make(chan struct{})
		wg.Add(2)
		go func() { defer wg.Done(); <-start; cr, cerr = do("POST", invURL+"/reservations/"+rid+"/commit", nil) }()
		go func() { defer wg.Done(); <-start; rr, rerr = do("POST", invURL+"/reservations/"+rid+"/release", nil) }()
		close(start)
		wg.Wait()
		if cerr != nil || rerr != nil {
			t.Fatalf("round %d: transport error: commit=%v release=%v", round, cerr, rerr)
		}
		if rr.Status != 200 || str(rr.Body["status"]) != "released" {
			t.Fatalf("round %d: release racing a commit: want 200 released, got %d: %s", round, rr.Status, rr.Raw)
		}
		// commit either ran first (200) or found the hold already released (409).
		if cr.Status != 200 && !(cr.Status == 409 && cr.errCode() == "INVALID_STATE") {
			t.Fatalf("round %d: commit racing a release: want 200 or 409 INVALID_STATE, got %d: %s", round, cr.Status, cr.Raw)
		}
		g := call(t, "GET", invURL+"/reservations/"+rid, nil)
		expect(t, g, 200, "")
		if str(g.Body["status"]) != "released" {
			t.Fatalf("round %d: final reservation status %v", round, g.Body["status"])
		}
		kb1, dk1 := stock(t, "KB-ERGO-01"), stock(t, "DK-TB4")
		if kb1 != kb0 || dk1 != dk0 {
			t.Fatalf("round %d: stock wrong after commit/release race: %+v -> %+v, %+v -> %+v", round, kb0, kb1, dk0, dk1)
		}
		for _, it := range []item{kb1, dk1} {
			if it.OnHand < 0 || it.Reserved < 0 || it.Available < 0 {
				t.Fatalf("round %d: negative stock: %+v", round, it)
			}
		}
	}
}

func TestF19_CancelAnswerLostAfterRelease(t *testing.T) {
	for _, paid := range []bool{false, true} {
		hs0 := stock(t, "HS-ANC-03")
		o := createOrder(t, ln{"HS-ANC-03", 2})
		id := str(o["id"])
		total := num(o["total_cents"])
		if paid {
			pay(t, id)
		}
		before := getOrder(t, id)
		// inventory-svc releases the hold, but order-svc never gets the answer to
		// that first release. One-shot: a retry by the implementation is answered.
		dropNextAnswer("/release")
		r := cancel(t, id, map[string]any{"reason": "lost answer"})
		if !dropWasUsed() {
			t.Fatalf("paid=%v: setup: cancel never called POST /reservations/{id}/release: %s", paid, r.Raw)
		}
		res := call(t, "GET", invURL+"/reservations/"+str(o["reservation_id"]), nil)
		if str(res.Body["status"]) != "released" {
			t.Fatalf("paid=%v: setup: reservation should be released by inventory-svc: %s", paid, res.Raw)
		}
		switch r.Status {
		case 502:
			// No retry inside cancel: the order is wholly unchanged, no event.
			expect(t, r, 502, "INVENTORY_UNAVAILABLE")
			sameOrder(t, fmt.Sprintf("paid=%v: release answer lost", paid), before.Body, getOrder(t, id).Body)
			if n := count(eventTypes(t, id), "cancelled"); n != 0 {
				t.Fatalf("paid=%v: cancelled event recorded although cancel answered 502", paid)
			}
			// The client retries; inventory-svc already released, so stock must not come back twice.
			r = cancel(t, id, map[string]any{"reason": "lost answer"})
			expect(t, r, 200, "")
		case 200:
			// The implementation retried the release itself.
		default:
			t.Fatalf("paid=%v: cancel with a lost release answer: want 200 or 502, got %d: %s", paid, r.Status, r.Raw)
		}
		if str(r.Body["status"]) != "cancelled" {
			t.Fatalf("paid=%v: status after cancel: %s", paid, r.Raw)
		}
		want := 0
		if paid {
			want = total
		}
		if v, ok := r.Body["refund_cents"]; !ok || num(v) != want {
			t.Fatalf("paid=%v: refund_cents = %v, want %d", paid, r.Body["refund_cents"], want)
		}
		sameOrder(t, fmt.Sprintf("paid=%v: GET after cancel", paid), r.Body, getOrder(t, id).Body)
		if n := count(eventTypes(t, id), "cancelled"); n != 1 {
			t.Fatalf("paid=%v: want exactly 1 cancelled event, got %d", paid, n)
		}
		if hs1 := stock(t, "HS-ANC-03"); hs1 != hs0 {
			t.Fatalf("paid=%v: stock not returned exactly once: %+v -> %+v", paid, hs0, hs1)
		}
	}
}
