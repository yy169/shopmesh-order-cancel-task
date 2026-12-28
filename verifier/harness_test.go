// Package verifier is a black-box acceptance suite for the shopmesh task.
// It builds ./cmd/inventory-svc and ./cmd/order-svc from $WORKSPACE, starts
// them on free ports with the verifier's own seed data, and talks to them only
// over HTTP. Inventory state is always read from inventory-svc directly.
package verifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var (
	orderURL string
	invURL   string
	// proxyMode controls the proxy between order-svc and inventory-svc:
	// 0 = forward, 1 = answer 503, 2 = drop the connection without forwarding,
	// 3 = forward to inventory-svc, then drop the connection instead of answering
	// (the inventory change happened, but order-svc never hears about it).
	proxyMode atomic.Int32
	// proxyDropOnce, when set, applies mode 3 to ONE request only: the next
	// request whose path ends with *proxyDropOnce is forwarded to inventory-svc
	// and its answer dropped; the setting then clears itself, so a retry by
	// order-svc goes through normally. An implementation that does not retry
	// sees one lost answer; one that retries can still succeed.
	proxyDropOnce atomic.Pointer[string]
	// proxyDelayMS delays every request before it is forwarded. If order-svc
	// gives up (closes the connection) during the delay, nothing is forwarded.
	proxyDelayMS atomic.Int32
	// proxyHold, when set, holds the response of the first request whose path
	// ends with hold.suffix: the request IS forwarded and applied by
	// inventory-svc, then the answer to order-svc waits until hold.release is
	// closed. hold.arrived is closed once inventory-svc has answered. This makes
	// the order "which call reached inventory first" deterministic in F10.
	proxyHold atomic.Pointer[hold]
	client    = &http.Client{Timeout: 10 * time.Second}
)

type hold struct {
	suffix  string
	arrived chan struct{}
	release chan struct{}
	used    atomic.Bool
}

func newHold(suffix string) *hold {
	return &hold{suffix: suffix, arrived: make(chan struct{}), release: make(chan struct{})}
}

// exeSuffix is ".exe" on Windows, where exec needs the extension to find a binary.
func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// dumpLogs prints the tail of each service log, to help debug a failing run.
func dumpLogs(dir string) {
	for _, name := range []string{"inventory-svc", "order-svc"} {
		b, err := os.ReadFile(filepath.Join(dir, name+".log"))
		if err != nil {
			continue
		}
		if len(b) > 8192 {
			b = b[len(b)-8192:]
		}
		fmt.Fprintf(os.Stderr, "---- %s log (tail) ----\n%s\n", name, b)
	}
}

func freePort() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	return l.Addr().String(), nil
}

// waitHealthy waits until base answers /healthz with 200 while the service
// process (exited is closed when it ends) is still running. freePort releases
// the port before the service binds it, so with several verifiers running at
// once another process can take the port first: the service then exits, and
// /healthz would be answered by someone else's service. So the process must
// still be alive a moment after the first healthy answer.
func waitHealthy(base string, exited <-chan struct{}) error {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			return fmt.Errorf("%s: service exited before it became healthy (port taken?)", base)
		default:
		}
		resp, err := client.Get(base + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				select {
				case <-exited:
					return fmt.Errorf("%s: service exited; /healthz was answered by another process", base)
				case <-time.After(500 * time.Millisecond):
					return nil
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("%s did not become healthy", base)
}

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ws := os.Getenv("WORKSPACE")
	if ws == "" {
		fmt.Fprintln(os.Stderr, "WORKSPACE must point at the workspace to verify")
		return 2
	}
	ws, _ = filepath.Abs(ws)
	fixtures, _ := filepath.Abs("fixtures")
	bin, err := os.MkdirTemp("", "shopmesh-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer os.RemoveAll(bin)
	// VERIFIER_BUILD_RACE=1 (set by run.sh when -race is available) builds the
	// services under test with the race detector as well.
	buildArgs := []string{"build"}
	if os.Getenv("VERIFIER_BUILD_RACE") == "1" {
		buildArgs = append(buildArgs, "-race")
	}
	for _, name := range []string{"inventory-svc", "order-svc"} {
		args := append(append([]string{}, buildArgs...), "-o", filepath.Join(bin, name+exeSuffix()), "./cmd/"+name)
		cmd := exec.Command("go", args...)
		cmd.Dir = ws
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "build %s failed: %v\n", name, err)
			return 2
		}
	}

	logDir := os.Getenv("SERVICE_LOG_DIR")
	if logDir == "" {
		logDir = bin
	}
	// launch starts a service on a free port (env gets the address) and waits
	// until it is healthy. If the port was taken by another process in the
	// meantime the service exits; launch then retries on a new port.
	// The returned stop is idempotent: it kills the process and waits for it, so
	// its binary and log are no longer held open (on Windows an open file cannot
	// be removed) and its log is complete before it is read.
	launch := func(name string, env func(addr string) []string) (string, func(), error) {
		var lastErr error
		for attempt := 0; attempt < 5; attempt++ {
			addr, err := freePort()
			if err != nil {
				return "", nil, err
			}
			cmd := exec.Command(filepath.Join(bin, name+exeSuffix()))
			cmd.Dir = ws
			cmd.Env = append(os.Environ(), env(addr)...)
			f, err := os.Create(filepath.Join(logDir, name+".log"))
			if err != nil {
				return "", nil, err
			}
			cmd.Stdout, cmd.Stderr = f, f
			err = cmd.Start()
			f.Close() // the child keeps its own handle; closing ours lets Windows delete the temp dir later
			if err != nil {
				return "", nil, err
			}
			exited := make(chan struct{})
			go func() { _ = cmd.Wait(); close(exited) }()
			var once sync.Once
			stop := func() { once.Do(func() { _ = cmd.Process.Kill(); <-exited }) }
			base := "http://" + addr
			if lastErr = waitHealthy(base, exited); lastErr == nil {
				return base, stop, nil
			}
			stop()
		}
		return "", nil, fmt.Errorf("%s: %v", name, lastErr)
	}
	var stopInv func()
	invURL, stopInv, err = launch("inventory-svc", func(addr string) []string {
		return []string{"INVENTORY_ADDR=" + addr, "INVENTORY_FILE=" + filepath.Join(fixtures, "inventory.json")}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer stopInv() // safety net for early returns

	// Proxy between order-svc and inventory-svc, so tests can simulate an outage.
	target, _ := url.Parse(invURL)
	rp := httputil.NewSingleHostReverseProxy(target)
	proxy := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d := proxyDelayMS.Load(); d > 0 {
			select {
			case <-time.After(time.Duration(d) * time.Millisecond):
			case <-r.Context().Done():
				return // order-svc gave up: forward nothing
			}
		}
		drop := func() {
			if hj, ok := w.(http.Hijacker); ok {
				if c, _, err := hj.Hijack(); err == nil {
					c.Close()
				}
			}
		}
		if p := proxyDropOnce.Load(); p != nil && strings.HasSuffix(r.URL.Path, *p) && proxyDropOnce.CompareAndSwap(p, nil) {
			rp.ServeHTTP(httptest.NewRecorder(), r)
			drop()
			return
		}
		switch proxyMode.Load() {
		case 1:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, `{"error":{"code":"UNAVAILABLE","message":"injected outage"}}`)
			return
		case 2:
			drop()
			return
		case 3:
			rp.ServeHTTP(httptest.NewRecorder(), r)
			drop()
			return
		}
		if h := proxyHold.Load(); h != nil && strings.HasSuffix(r.URL.Path, h.suffix) && h.used.CompareAndSwap(false, true) {
			rec := httptest.NewRecorder()
			rp.ServeHTTP(rec, r)
			close(h.arrived)
			select {
			case <-h.release:
			case <-time.After(5 * time.Second):
			}
			for k, v := range rec.Header() {
				w.Header()[k] = v
			}
			w.WriteHeader(rec.Code)
			w.Write(rec.Body.Bytes())
			return
		}
		rp.ServeHTTP(w, r)
	})}
	pl, _ := net.Listen("tcp", "127.0.0.1:0")
	go proxy.Serve(pl)
	defer proxy.Shutdown(context.Background())

	var stopOrd func()
	orderURL, stopOrd, err = launch("order-svc", func(addr string) []string {
		return []string{"ORDER_ADDR=" + addr, "INVENTORY_URL=http://" + pl.Addr().String(), "CATALOG_FILE=" + filepath.Join(fixtures, "catalog.json")}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer stopOrd() // safety net for early returns
	code := m.Run()
	// Stop both services (and wait for them) before their logs are read.
	stopOrd()
	stopInv()
	// With -race the services report data races to their logs; any report fails the run.
	if raceReported(logDir) {
		fmt.Fprintln(os.Stderr, "FAIL: a service under test reported WARNING: DATA RACE")
		code = 1
	}
	if code != 0 {
		dumpLogs(logDir)
	}
	return code
}

// ---- HTTP helpers ----

type resp struct {
	Status int
	Body   map[string]any
	Raw    string
}

func (r resp) errCode() string {
	if e, ok := r.Body["error"].(map[string]any); ok {
		s, _ := e["code"].(string)
		return s
	}
	return ""
}

// do performs one request; it never calls t.Fatal, so it is safe in goroutines.
func do(method, u string, body any) (resp, error) {
	var rdr io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rdr = bytes.NewBufferString(b)
	default:
		j, _ := json.Marshal(b)
		rdr = bytes.NewReader(j)
	}
	req, err := http.NewRequest(method, u, rdr)
	if err != nil {
		return resp{}, err
	}
	if rdr != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hr, err := client.Do(req)
	if err != nil {
		return resp{}, fmt.Errorf("%s %s: %v", method, u, err)
	}
	defer hr.Body.Close()
	raw, _ := io.ReadAll(hr.Body)
	out := resp{Status: hr.StatusCode, Raw: string(raw)}
	_ = json.Unmarshal(raw, &out.Body)
	return out, nil
}

// call is do for the test goroutine: a transport error fails the test.
func call(t *testing.T, method, u string, body any) resp {
	t.Helper()
	r, err := do(method, u, body)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func expect(t *testing.T, r resp, status int, code string) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("want HTTP %d, got %d: %s", status, r.Status, r.Raw)
	}
	if code != "" && r.errCode() != code {
		t.Fatalf("want error code %q, got %q: %s", code, r.errCode(), r.Raw)
	}
}

type item struct{ OnHand, Reserved, Available int }

func stock(t *testing.T, sku string) item {
	t.Helper()
	r := call(t, "GET", invURL+"/items/"+sku, nil)
	expect(t, r, 200, "")
	return item{num(r.Body["on_hand"]), num(r.Body["reserved"]), num(r.Body["available"])}
}

func num(v any) int {
	f, _ := v.(float64)
	return int(f)
}

func str(v any) string { s, _ := v.(string); return s }

type ln struct {
	SKU string `json:"sku"`
	Qty int    `json:"qty"`
}

var custSeq atomic.Int32

func newCustomer() string { return fmt.Sprintf("cust-%d-%d", time.Now().UnixNano(), custSeq.Add(1)) }

func createOrder(t *testing.T, lines ...ln) map[string]any {
	t.Helper()
	r := call(t, "POST", orderURL+"/orders", map[string]any{"customer_id": newCustomer(), "lines": lines})
	expect(t, r, 201, "")
	return r.Body
}

func pay(t *testing.T, id string) {
	t.Helper()
	expect(t, call(t, "POST", orderURL+"/orders/"+id+"/pay", nil), 200, "")
}

func eventTypes(t *testing.T, id string) []string {
	t.Helper()
	var out []string
	for _, e := range events(t, id) {
		out = append(out, e.Type)
	}
	return out
}

type event struct{ Type, At string }

func events(t *testing.T, id string) []event {
	t.Helper()
	r := call(t, "GET", orderURL+"/orders/"+id+"/events", nil)
	expect(t, r, 200, "")
	var out []event
	evs, _ := r.Body["events"].([]any)
	for _, e := range evs {
		m, _ := e.(map[string]any)
		out = append(out, event{str(m["type"]), str(m["at"])})
	}
	return out
}

func count(xs []string, x string) int {
	n := 0
	for _, v := range xs {
		if v == x {
			n++
		}
	}
	return n
}

// raceReported reports whether any service log in dir contains a race-detector report.
func raceReported(dir string) bool {
	logs, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	for _, l := range logs {
		if b, err := os.ReadFile(l); err == nil && strings.Contains(string(b), "WARNING: DATA RACE") {
			return true
		}
	}
	return false
}
