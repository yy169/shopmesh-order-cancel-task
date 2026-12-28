# 验证记录

以下全部为在仓库根目录真实运行的命令与原始输出（未删改），运行于 2026-12-28。

## 环境

```
$ go version
go version go1.23.4 linux/arm64
$ uname -srm
Linux 6.12.110+ aarch64
```

无数据库、无 Docker；两个服务纯内存，只依赖 Go 标准库。未启用 `-race`（该机器无 cgo/gcc）；`verifier/run.sh` 在有 gcc 的环境会自动加 `-race`。

## 1. 参考解通过（退出码 0）

```
$ ./verifier/run.sh solution; echo exit=$?
== go version: go version go1.23.4 linux/arm64
== workspace: solution
== step 1/2: workspace vet + unit tests 
?   	github.com/yy169/shopmesh/cmd/inventory-svc	[no test files]
?   	github.com/yy169/shopmesh/cmd/order-svc	[no test files]
?   	github.com/yy169/shopmesh/internal/httpx	[no test files]
ok  	github.com/yy169/shopmesh/internal/inventory	0.002s
ok  	github.com/yy169/shopmesh/internal/order	0.008s
== step 2/2: black-box verifier 
=== RUN   TestF01_CancelPendingReleasesHold
--- PASS: TestF01_CancelPendingReleasesHold (0.01s)
=== RUN   TestF02_CancelPaidRestocksAndRefunds
--- PASS: TestF02_CancelPaidRestocksAndRefunds (0.00s)
=== RUN   TestF03_ShippedIsNotCancellable
--- PASS: TestF03_ShippedIsNotCancellable (0.00s)
=== RUN   TestF04_CancelIsIdempotent
--- PASS: TestF04_CancelIsIdempotent (0.00s)
=== RUN   TestF05_ConcurrentCancelsReturnStockOnce
--- PASS: TestF05_ConcurrentCancelsReturnStockOnce (0.01s)
=== RUN   TestF06_CancelledOrderIsTerminal
--- PASS: TestF06_CancelledOrderIsTerminal (0.00s)
=== RUN   TestF07_CancelValidation
--- PASS: TestF07_CancelValidation (0.00s)
=== RUN   TestF08_InventoryOutageLeavesOrderUntouched
--- PASS: TestF08_InventoryOutageLeavesOrderUntouched (0.00s)
=== RUN   TestF09_InventoryReleaseEndpoint
--- PASS: TestF09_InventoryReleaseEndpoint (0.00s)
=== RUN   TestF10_PayAndCancelRaceStaysConsistent
--- PASS: TestF10_PayAndCancelRaceStaysConsistent (0.46s)
=== RUN   TestF11_CancelInputRulesAndPrecedence
--- PASS: TestF11_CancelInputRulesAndPrecedence (0.00s)
=== RUN   TestR01_Health
--- PASS: TestR01_Health (0.00s)
=== RUN   TestR02_CreateReservesStockAndPrices
--- PASS: TestR02_CreateReservesStockAndPrices (0.00s)
=== RUN   TestR03_InsufficientStockIsAllOrNothing
--- PASS: TestR03_InsufficientStockIsAllOrNothing (0.00s)
=== RUN   TestR04_PayCommitsStock
--- PASS: TestR04_PayCommitsStock (0.00s)
=== RUN   TestR05_ShipAndEvents
--- PASS: TestR05_ShipAndEvents (0.00s)
=== RUN   TestR06_Validation
--- PASS: TestR06_Validation (0.00s)
=== RUN   TestR07_ListByCustomer
--- PASS: TestR07_ListByCustomer (0.00s)
=== RUN   TestR08_InventoryDownOnCreate
--- PASS: TestR08_InventoryDownOnCreate (0.00s)
PASS
ok  	shopmesh-verifier	1.659s
exit=0
```

## 2. 初始 workspace 不通过（退出码 1）：11 项新功能全挂，8 项回归全过

```
$ ./verifier/run.sh workspace; echo exit=$?
== go version: go version go1.23.4 linux/arm64
== workspace: workspace
== step 1/2: workspace vet + unit tests 
?   	github.com/yy169/shopmesh/cmd/inventory-svc	[no test files]
?   	github.com/yy169/shopmesh/cmd/order-svc	[no test files]
?   	github.com/yy169/shopmesh/internal/httpx	[no test files]
ok  	github.com/yy169/shopmesh/internal/inventory	0.006s
ok  	github.com/yy169/shopmesh/internal/order	0.005s
== step 2/2: black-box verifier 
=== RUN   TestF01_CancelPendingReleasesHold
    cancel_test.go:22: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF01_CancelPendingReleasesHold (0.00s)
=== RUN   TestF02_CancelPaidRestocksAndRefunds
    cancel_test.go:58: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF02_CancelPaidRestocksAndRefunds (0.00s)
=== RUN   TestF03_ShippedIsNotCancellable
    cancel_test.go:77: want HTTP 409, got 404: 404 page not found
--- FAIL: TestF03_ShippedIsNotCancellable (0.00s)
=== RUN   TestF04_CancelIsIdempotent
    cancel_test.go:96: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF04_CancelIsIdempotent (0.00s)
=== RUN   TestF05_ConcurrentCancelsReturnStockOnce
    cancel_test.go:130: paid=false: concurrent cancel #0 got HTTP 404
--- FAIL: TestF05_ConcurrentCancelsReturnStockOnce (0.00s)
=== RUN   TestF06_CancelledOrderIsTerminal
    cancel_test.go:146: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF06_CancelledOrderIsTerminal (0.00s)
=== RUN   TestF07_CancelValidation
    cancel_test.go:158: want error code "NOT_FOUND", got "": 404 page not found
--- FAIL: TestF07_CancelValidation (0.00s)
=== RUN   TestF08_InventoryOutageLeavesOrderUntouched
    cancel_test.go:193: want HTTP 502, got 404: 404 page not found
--- FAIL: TestF08_InventoryOutageLeavesOrderUntouched (0.00s)
=== RUN   TestF09_InventoryReleaseEndpoint
    cancel_test.go:217: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF09_InventoryReleaseEndpoint (0.00s)
=== RUN   TestF10_PayAndCancelRaceStaysConsistent
    cancel_test.go:266: round 0: cancel got HTTP 404: 404 page not found
--- FAIL: TestF10_PayAndCancelRaceStaysConsistent (0.08s)
=== RUN   TestF11_CancelInputRulesAndPrecedence
    cancel_test.go:292: want error code "NOT_FOUND", got "": 404 page not found
--- FAIL: TestF11_CancelInputRulesAndPrecedence (0.00s)
=== RUN   TestR01_Health
--- PASS: TestR01_Health (0.00s)
=== RUN   TestR02_CreateReservesStockAndPrices
--- PASS: TestR02_CreateReservesStockAndPrices (0.00s)
=== RUN   TestR03_InsufficientStockIsAllOrNothing
--- PASS: TestR03_InsufficientStockIsAllOrNothing (0.00s)
=== RUN   TestR04_PayCommitsStock
--- PASS: TestR04_PayCommitsStock (0.00s)
=== RUN   TestR05_ShipAndEvents
--- PASS: TestR05_ShipAndEvents (0.00s)
=== RUN   TestR06_Validation
--- PASS: TestR06_Validation (0.00s)
=== RUN   TestR07_ListByCustomer
--- PASS: TestR07_ListByCustomer (0.00s)
=== RUN   TestR08_InventoryDownOnCreate
--- PASS: TestR08_InventoryDownOnCreate (0.00s)
FAIL
FAIL	shopmesh-verifier	1.170s
FAIL
exit=1
```

## 3. 验收器自检：错误实现都被抓，另一种正确实现通过

```
$ ./scripts/selfcheck.sh; echo exit=$?
go: go version go1.23.4 linux/arm64
ok   initial workspace fails the feature tests
ok   initial workspace passes all regression tests
ok   reference solution passes
ok   alt1-global-lock (correct alternative) passes
ok   m1-no-stock-release is caught: TestF01_CancelPendingReleasesHold,TestF02_CancelPaidRestocksAndRefunds,TestF04_CancelIsIdempotent,TestF05_ConcurrentCancelsReturnStockOnce,TestF06_CancelledOrderIsTerminal,TestF08_InventoryOutageLeavesOrderUntouched,TestF10_PayAndCancelRaceStaysConsistent
ok   m2-release-not-idempotent is caught: TestF09_InventoryReleaseEndpoint
ok   m3-shipped-cancellable is caught: TestF03_ShippedIsNotCancellable
ok   m4-no-order-lock is caught: TestF10_PayAndCancelRaceStaysConsistent
ok   m5-no-refund is caught: TestF02_CancelPaidRestocksAndRefunds,TestF10_PayAndCancelRaceStaysConsistent
ok   m6-ignore-inventory-error is caught: TestF08_InventoryOutageLeavesOrderUntouched
ok   m7-validate-before-lookup is caught: TestF11_CancelInputRulesAndPrecedence
exit=0
```

## 4. 手动启动与调用（参考解）

```
$ ./scripts/run-local.sh solution &
$ curl -s localhost:8080/healthz
{"service":"order","status":"ok"}
$ curl -s localhost:8081/items/MN-27-4K
{"sku":"MN-27-4K","name":"27-inch 4K monitor","on_hand":15,"reserved":0,"available":15}
$ curl -s -X POST localhost:8080/orders -d '{"customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":2}]}'
{"id":"ord-000001","customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":2,"unit_price_cents":42900}],"total_cents":85800,"status":"pending_payment","reservation_id":"res-000001","created_at":"2026-12-28T10:53:38.026745118Z","updated_at":"2026-12-28T10:53:38.026745118Z","refund_cents":0}
$ curl -s -X POST localhost:8080/orders/ord-000001/pay
{"error":{"code":"INVALID_STATE","message":"invalid state: inventory: invalid state: reservation is released"}}
$ curl -s localhost:8081/items/MN-27-4K
{"sku":"MN-27-4K","name":"27-inch 4K monitor","on_hand":15,"reserved":0,"available":15}
$ curl -s -X POST localhost:8080/orders/ord-000001/cancel -d '{"reason":" damaged in transit ","source":"app"}'
{"id":"ord-000001","customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":2,"unit_price_cents":42900}],"total_cents":85800,"status":"cancelled","reservation_id":"res-000001","created_at":"2026-12-28T10:53:38.026745118Z","updated_at":"2026-12-28T10:53:38.052434583Z","cancel_reason":"damaged in transit","cancelled_at":"2026-12-28T10:53:38.052434583Z","refund_cents":0}
$ curl -s localhost:8081/items/MN-27-4K
{"sku":"MN-27-4K","name":"27-inch 4K monitor","on_hand":15,"reserved":0,"available":15}
$ curl -s localhost:8080/orders/ord-000001/events
{"events":[{"type":"created","at":"2026-12-28T10:53:38.026745118Z"},{"type":"cancelled","at":"2026-12-28T10:53:38.052434583Z"}],"order_id":"ord-000001"}
```
