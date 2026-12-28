# 验证记录

**对应代码 commit：`b4652d5`**（本轮 review 修改的全部代码、验收器、文档都在这个 commit 里）。下面 §1–§5 的命令全部在 `b4652d5` 的工作树上、于仓库根目录真实运行，输出为原始输出（未删改），运行于 2026-12-28。紧随其后的提交只新增/修改本文件（`VERIFICATION.md`），不改任何代码、测试或其他文档。所有路径均为相对仓库根目录的相对路径。

## 环境

```
$ go version
go version go1.23.4 linux/arm64
$ uname -srm
Linux 6.12.110+ aarch64
$ git --version
git version 2.47.3
```

- 无数据库、无 Docker；两个服务纯内存，只依赖 Go 标准库。
- **本机没有 cgo/gcc，所以 §1–§5 的本机记录都没有启用 `-race`**（`run.sh` 输出里的 `step 1/2`、`step 2/2` 后面因此没有 `-race`）。`-race` 路径的实跑见 §6（GitHub Actions）。

## 1. 参考解通过（退出码 0）：19 项新功能 + 9 项回归全过

```
$ ./verifier/run.sh solution; echo exit=$?
== go version: go version go1.23.4 linux/arm64
== workspace: solution
== step 1/2: workspace vet + unit tests 
?   	github.com/yy169/shopmesh/cmd/inventory-svc	[no test files]
?   	github.com/yy169/shopmesh/cmd/order-svc	[no test files]
?   	github.com/yy169/shopmesh/internal/httpx	[no test files]
ok  	github.com/yy169/shopmesh/internal/inventory	0.002s
ok  	github.com/yy169/shopmesh/internal/order	0.007s
== step 2/2: black-box verifier 
=== RUN   TestF01_CancelPendingReleasesHold
--- PASS: TestF01_CancelPendingReleasesHold (0.00s)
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
--- PASS: TestF08_InventoryOutageLeavesOrderUntouched (0.01s)
=== RUN   TestF09_InventoryReleaseEndpoint
--- PASS: TestF09_InventoryReleaseEndpoint (0.00s)
=== RUN   TestF10_PayAndCancelRaceStaysConsistent
--- PASS: TestF10_PayAndCancelRaceStaysConsistent (0.81s)
=== RUN   TestF11_CancelInputRulesAndPrecedence
--- PASS: TestF11_CancelInputRulesAndPrecedence (0.00s)
=== RUN   TestF12_ValidationBeforeNotCancellableBeforeInventory
--- PASS: TestF12_ValidationBeforeNotCancellableBeforeInventory (0.00s)
=== RUN   TestF13_AlreadyCancelledIgnoresInventoryOutage
--- PASS: TestF13_AlreadyCancelledIgnoresInventoryOutage (0.00s)
=== RUN   TestF14_PayAnswerLostAfterCommit
--- PASS: TestF14_PayAnswerLostAfterCommit (0.00s)
=== RUN   TestF15_InventoryTimeout
--- PASS: TestF15_InventoryTimeout (3.00s)
=== RUN   TestF16_CancelBodyMustBeJSONObject
--- PASS: TestF16_CancelBodyMustBeJSONObject (0.00s)
=== RUN   TestF17_CancelResultIsStored
--- PASS: TestF17_CancelResultIsStored (0.00s)
=== RUN   TestF18_ConcurrentInventoryRelease
--- PASS: TestF18_ConcurrentInventoryRelease (0.02s)
=== RUN   TestF19_CancelAnswerLostAfterRelease
--- PASS: TestF19_CancelAnswerLostAfterRelease (0.01s)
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
=== RUN   TestR09_InventoryAndOrderContract
--- PASS: TestR09_InventoryAndOrderContract (0.00s)
PASS
ok  	shopmesh-verifier	5.905s
exit=0
```

同一 commit 上共连续运行 3 次 `./verifier/run.sh solution`，3 次退出码均为 0（第 2、3 次的最后两行分别为 `ok  	shopmesh-verifier	5.864s` / `exit=0` 与 `ok  	shopmesh-verifier	5.892s` / `exit=0`）。

## 2. 初始 workspace 不通过（退出码 1）：19 项新功能全挂，9 项回归全过

验收器失败时会打印两个服务的日志尾部（见末尾）。

```
$ ./verifier/run.sh workspace; echo exit=$?
== go version: go version go1.23.4 linux/arm64
== workspace: workspace
== step 1/2: workspace vet + unit tests 
?   	github.com/yy169/shopmesh/cmd/inventory-svc	[no test files]
?   	github.com/yy169/shopmesh/cmd/order-svc	[no test files]
?   	github.com/yy169/shopmesh/internal/httpx	[no test files]
ok  	github.com/yy169/shopmesh/internal/inventory	0.002s
ok  	github.com/yy169/shopmesh/internal/order	0.005s
== step 2/2: black-box verifier 
=== RUN   TestF01_CancelPendingReleasesHold
    cancel_test.go:91: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF01_CancelPendingReleasesHold (0.00s)
=== RUN   TestF02_CancelPaidRestocksAndRefunds
    cancel_test.go:127: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF02_CancelPaidRestocksAndRefunds (0.00s)
=== RUN   TestF03_ShippedIsNotCancellable
    cancel_test.go:152: want HTTP 409, got 404: 404 page not found
--- FAIL: TestF03_ShippedIsNotCancellable (0.00s)
=== RUN   TestF04_CancelIsIdempotent
    cancel_test.go:171: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF04_CancelIsIdempotent (0.00s)
=== RUN   TestF05_ConcurrentCancelsReturnStockOnce
    cancel_test.go:215: paid=false: concurrent cancel #0 got HTTP 404
--- FAIL: TestF05_ConcurrentCancelsReturnStockOnce (0.00s)
=== RUN   TestF06_CancelledOrderIsTerminal
    cancel_test.go:231: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF06_CancelledOrderIsTerminal (0.00s)
=== RUN   TestF07_CancelValidation
    cancel_test.go:243: want error code "NOT_FOUND", got "": 404 page not found
--- FAIL: TestF07_CancelValidation (0.00s)
=== RUN   TestF08_InventoryOutageLeavesOrderUntouched
    cancel_test.go:284: want HTTP 502, got 404: 404 page not found
--- FAIL: TestF08_InventoryOutageLeavesOrderUntouched (0.00s)
=== RUN   TestF09_InventoryReleaseEndpoint
    cancel_test.go:313: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF09_InventoryReleaseEndpoint (0.00s)
=== RUN   TestF10_PayAndCancelRaceStaysConsistent
    cancel_test.go:392: round 0: cancel got HTTP 404: 404 page not found
--- FAIL: TestF10_PayAndCancelRaceStaysConsistent (0.20s)
=== RUN   TestF11_CancelInputRulesAndPrecedence
    cancel_test.go:418: want error code "NOT_FOUND", got "": 404 page not found
--- FAIL: TestF11_CancelInputRulesAndPrecedence (0.00s)
=== RUN   TestF12_ValidationBeforeNotCancellableBeforeInventory
    cancel_test.go:457: want HTTP 400, got 404: 404 page not found
--- FAIL: TestF12_ValidationBeforeNotCancellableBeforeInventory (0.00s)
=== RUN   TestF13_AlreadyCancelledIgnoresInventoryOutage
    cancel_test.go:483: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF13_AlreadyCancelledIgnoresInventoryOutage (0.00s)
=== RUN   TestF14_PayAnswerLostAfterCommit
    cancel_test.go:535: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF14_PayAnswerLostAfterCommit (0.00s)
=== RUN   TestF15_InventoryTimeout
    cancel_test.go:563: want HTTP 502, got 404: 404 page not found
--- FAIL: TestF15_InventoryTimeout (0.00s)
=== RUN   TestF16_CancelBodyMustBeJSONObject
    cancel_test.go:586: body null: want 400 VALIDATION_ERROR, got 404: 404 page not found
--- FAIL: TestF16_CancelBodyMustBeJSONObject (0.00s)
=== RUN   TestF17_CancelResultIsStored
    cancel_test.go:627: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF17_CancelResultIsStored (0.00s)
=== RUN   TestF18_ConcurrentInventoryRelease
    cancel_test.go:676: round 0 (committed=false): release #0: want 200 with reservation_id "res-000016" and status released, got 404: 404 page not found
--- FAIL: TestF18_ConcurrentInventoryRelease (0.00s)
=== RUN   TestF19_CancelAnswerLostAfterRelease
    cancel_test.go:739: paid=false: setup: cancel never called POST /reservations/{id}/release: 404 page not found
--- FAIL: TestF19_CancelAnswerLostAfterRelease (0.00s)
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
=== RUN   TestR09_InventoryAndOrderContract
--- PASS: TestR09_InventoryAndOrderContract (0.00s)
FAIL
---- inventory-svc log (tail) ----
2026/12/28 15:50:46 inventory-svc listening on 127.0.0.1:42767 (7 items)

---- order-svc log (tail) ----
2026/12/28 15:50:47 order-svc listening on 127.0.0.1:35051, inventory at http://127.0.0.1:35717

FAIL	shopmesh-verifier	2.283s
FAIL
exit=1
```

## 3. 验收器自检：每个错误实现都被具名测试抓到，另一种正确实现通过

`selfcheck.sh` 对每个变异体先 `git apply`、`go build ./...`、`go vet ./...`，再跑黑盒验收；只有「能编译 + 至少一个具名测试 `--- FAIL: TestXxx`」才算被抓，否则自检本身失败。变异补丁不改动任何 `_test.go`。下面用 `JOBS=4` 并行跑；同一 commit 上又跑了第二次，输出与下面逐字相同。

```
$ JOBS=4 ./scripts/selfcheck.sh; echo exit=$?
go: go version go1.23.4 linux/arm64
ok   initial workspace fails: TestF01_CancelPendingReleasesHold,TestF02_CancelPaidRestocksAndRefunds,TestF03_ShippedIsNotCancellable,TestF04_CancelIsIdempotent,TestF05_ConcurrentCancelsReturnStockOnce,TestF06_CancelledOrderIsTerminal,TestF07_CancelValidation,TestF08_InventoryOutageLeavesOrderUntouched,TestF09_InventoryReleaseEndpoint,TestF10_PayAndCancelRaceStaysConsistent,TestF11_CancelInputRulesAndPrecedence,TestF12_ValidationBeforeNotCancellableBeforeInventory,TestF13_AlreadyCancelledIgnoresInventoryOutage,TestF14_PayAnswerLostAfterCommit,TestF15_InventoryTimeout,TestF16_CancelBodyMustBeJSONObject,TestF17_CancelResultIsStored,TestF18_ConcurrentInventoryRelease,TestF19_CancelAnswerLostAfterRelease
ok   initial workspace passes all regression tests (TestR*)
ok   reference solution passes
ok   alt1-global-lock (correct alternative) passes
ok   m01-no-stock-release is caught by: TestF01_CancelPendingReleasesHold,TestF02_CancelPaidRestocksAndRefunds,TestF04_CancelIsIdempotent,TestF05_ConcurrentCancelsReturnStockOnce,TestF06_CancelledOrderIsTerminal,TestF08_InventoryOutageLeavesOrderUntouched,TestF10_PayAndCancelRaceStaysConsistent,TestF14_PayAnswerLostAfterCommit,TestF15_InventoryTimeout,TestF19_CancelAnswerLostAfterRelease
ok   m02-release-not-idempotent is caught by: TestF09_InventoryReleaseEndpoint,TestF18_ConcurrentInventoryRelease,TestF19_CancelAnswerLostAfterRelease
ok   m03-shipped-cancellable is caught by: TestF03_ShippedIsNotCancellable,TestF12_ValidationBeforeNotCancellableBeforeInventory
ok   m04-no-order-lock is caught by: TestF10_PayAndCancelRaceStaysConsistent
ok   m05-no-refund is caught by: TestF02_CancelPaidRestocksAndRefunds,TestF04_CancelIsIdempotent,TestF08_InventoryOutageLeavesOrderUntouched,TestF10_PayAndCancelRaceStaysConsistent,TestF19_CancelAnswerLostAfterRelease
ok   m06-ignore-inventory-error is caught by: TestF08_InventoryOutageLeavesOrderUntouched,TestF15_InventoryTimeout
ok   m07-validate-before-lookup is caught by: TestF11_CancelInputRulesAndPrecedence,TestF16_CancelBodyMustBeJSONObject
ok   m08-shipped-check-before-validation is caught by: TestF12_ValidationBeforeNotCancellableBeforeInventory
ok   m09-release-on-already-cancelled is caught by: TestF13_AlreadyCancelledIgnoresInventoryOutage
ok   m10-release-missing-reservation-id is caught by: TestF09_InventoryReleaseEndpoint,TestF18_ConcurrentInventoryRelease
ok   m11-refund-cleared-on-repeat-cancel is caught by: TestF04_CancelIsIdempotent,TestF13_AlreadyCancelledIgnoresInventoryOutage
ok   m12-failed-release-touches-order is caught by: TestF08_InventoryOutageLeavesOrderUntouched,TestF15_InventoryTimeout,TestF19_CancelAnswerLostAfterRelease
ok   m13-no-inventory-timeout is caught by: TestF15_InventoryTimeout
ok   m14-non-object-body-accepted is caught by: TestF16_CancelBodyMustBeJSONObject
ok   m15-cancel-fields-not-stored is caught by: TestF04_CancelIsIdempotent,TestF10_PayAndCancelRaceStaysConsistent,TestF11_CancelInputRulesAndPrecedence,TestF13_AlreadyCancelledIgnoresInventoryOutage,TestF16_CancelBodyMustBeJSONObject,TestF17_CancelResultIsStored,TestF19_CancelAnswerLostAfterRelease
ok   m16-duplicate-sku-not-merged is caught by: TestR09_InventoryAndOrderContract
ok   m17-refund-from-inventory-state is caught by: TestF14_PayAnswerLostAfterCommit
ok   m18-release-before-cancellable-check is caught by: TestF03_ShippedIsNotCancellable,TestF12_ValidationBeforeNotCancellableBeforeInventory
selfcheck: all checks passed
exit=0
```

| 变异体 | 错误内容 | 抓到它的测试 |
|---|---|---|
| m01 | 取消时不调 release | F01 F02 F04 F05 F06 F08 F10 F14 F15 F19 |
| m02 | release 不幂等（重复回补） | F09 F18 F19（F19 为端到端：取消的 release 应答丢失后重试） |
| m03 | 已发货也能取消 | F03 F12 |
| m04 | 取消不加订单锁 | F10 |
| m05 | 已支付不退款 | F02 F04 F08 F10 F19 |
| m06 | 忽略库存错误照样取消 | F08 F15 |
| m07 | 先校验请求体再查订单（404 被 400 顶掉） | F11 F16 |
| m08 | 先判断可否取消再校验请求体（409 顶掉 400） | F12 |
| m09 | 已取消订单也先调 release | F13 |
| m10 | release 响应缺 `reservation_id` | F09 F18 |
| m11 | 重复取消返回 `refund_cents=0` | F04 F13 |
| m12 | 库存失败时仍改了订单 `updated_at` | F08 F15 F19 |
| m13 | 调库存服务不设超时 | F15 |
| m14 | 接受 `null` 等非对象请求体 | F16 |
| m15 | 取消字段没存到订单上 | F04 F10 F11 F13 F16 F17 F19 |
| m16 | inventory 不合并同 SKU 多行（超卖，回归） | R09 |
| m17 | 按库存实际释放来源决定退款，而不是订单状态 | F14 |
| m18 | 先调库存再判断可否取消 | F03 F12 |
| alt1 | 正确的另一种写法：全局锁 + 查表式回补 | 全部通过 |

关于「`inventory.Store.Release` 不加锁」：本轮新增了 F18（直接对 inventory-svc 20 路并发 `release`，以及 `commit`/`release` 并发），但**没有**为「Release 去锁」加变异体。作者在本机（2 核、无 `-race`）试了两种写法（完全去锁；先在锁内读状态、放锁后再加锁改库存），只跑 F05/F09/F18/F19 各 8 次，被抓次数都是 0/8——不开 `-race` 时这类数据竞争不会稳定表现为数值错乱，放进 `selfcheck.sh` 只会制造偶发失败。有 gcc 的环境里 `run.sh` 会以 `-race` 编译服务，此类问题由 `-race` + 服务日志扫描 `WARNING: DATA RACE` 兜底。

另外，本轮在 `JOBS=4` 下首次自检时，曾出现个别变异体被与其无关的测试「抓到」（如 m14 被 F02/F05 抓到）：原因是 `freePort()` 关闭端口后服务才去绑定，并行的另一个验收器可能先占用同一端口，被测服务绑定失败退出，`/healthz` 却由别的验收器的服务应答，于是两个验收器共用了同一个服务。`b4652d5` 已修复：`TestMain` 在服务首次健康后再确认其进程仍在运行，若已退出就换新端口重启（最多 5 次）。修复后上面两次自检的抓取结果一致、且每个变异体只被与其错误相关的测试抓到。

## 4. `solution.patch` 与 `solution/` 一致

```
$ cp -r workspace ws-copy && (cd ws-copy && git apply -p1 ../solution.patch) && diff -r ws-copy solution && echo "patch applies, ws-copy == solution"; echo exit=$?; rm -rf ws-copy
patch applies, ws-copy == solution
exit=0
```

（`solution.patch` 由 `diff -ruN workspace solution` 在 Linux（LF 换行）的源码树上生成。）

## 5. 手动启动与调用（参考解，干净环境）

先确认 8080/8081 上没有旧进程，再启动；结束时停掉 `run-local.sh`（它的 trap 会停掉两个服务并删除临时编译目录），并确认端口已释放、`solution/` 下没有残留。

```
$ curl -s localhost:8080/healthz || echo "8080 free"; curl -s localhost:8081/healthz || echo "8081 free"
8080 free
8081 free
$ ./scripts/run-local.sh solution &

$ curl -s localhost:8080/healthz
{"service":"order","status":"ok"}

$ curl -s localhost:8081/items/MN-27-4K
{"sku":"MN-27-4K","name":"27-inch 4K monitor","on_hand":15,"reserved":0,"available":15}

$ curl -s -X POST localhost:8080/orders -d '{"customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":1},{"sku":"MN-27-4K","qty":1}]}'
{"id":"ord-000001","customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":1,"unit_price_cents":42900},{"sku":"MN-27-4K","qty":1,"unit_price_cents":42900}],"total_cents":85800,"status":"pending_payment","reservation_id":"res-000001","created_at":"2026-12-28T15:53:12.490491496Z","updated_at":"2026-12-28T15:53:12.490491496Z","refund_cents":0}

$ curl -s -X POST localhost:8080/orders/ord-000001/pay
{"id":"ord-000001","customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":1,"unit_price_cents":42900},{"sku":"MN-27-4K","qty":1,"unit_price_cents":42900}],"total_cents":85800,"status":"paid","reservation_id":"res-000001","created_at":"2026-12-28T15:53:12.490491496Z","updated_at":"2026-12-28T15:53:12.502049008Z","refund_cents":0}

$ curl -s localhost:8081/items/MN-27-4K
{"sku":"MN-27-4K","name":"27-inch 4K monitor","on_hand":13,"reserved":0,"available":13}

$ curl -s -X POST localhost:8080/orders/ord-000001/cancel -d '{"reason":" damaged in transit ","source":"app"}'
{"id":"ord-000001","customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":1,"unit_price_cents":42900},{"sku":"MN-27-4K","qty":1,"unit_price_cents":42900}],"total_cents":85800,"status":"cancelled","reservation_id":"res-000001","created_at":"2026-12-28T15:53:12.490491496Z","updated_at":"2026-12-28T15:53:12.547044437Z","cancel_reason":"damaged in transit","cancelled_at":"2026-12-28T15:53:12.547044437Z","refund_cents":85800}

$ curl -s localhost:8081/items/MN-27-4K
{"sku":"MN-27-4K","name":"27-inch 4K monitor","on_hand":15,"reserved":0,"available":15}

$ curl -s localhost:8080/orders/ord-000001/events
{"events":[{"type":"created","at":"2026-12-28T15:53:12.490491496Z"},{"type":"paid","at":"2026-12-28T15:53:12.502049008Z"},{"type":"cancelled","at":"2026-12-28T15:53:12.547044437Z"}],"order_id":"ord-000001"}

$ curl -s -X POST localhost:8080/orders/ord-000001/cancel -d '{"reason":"again"}'
{"id":"ord-000001","customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":1,"unit_price_cents":42900},{"sku":"MN-27-4K","qty":1,"unit_price_cents":42900}],"total_cents":85800,"status":"cancelled","reservation_id":"res-000001","created_at":"2026-12-28T15:53:12.490491496Z","updated_at":"2026-12-28T15:53:12.547044437Z","cancel_reason":"damaged in transit","cancelled_at":"2026-12-28T15:53:12.547044437Z","refund_cents":85800}

$ curl -s localhost:8081/reservations/res-000001
{"reservation_id":"res-000001","order_id":"ord-000001","lines":[{"sku":"MN-27-4K","qty":2}],"status":"released","created_at":"2026-12-28T15:53:12.490364054Z","updated_at":"2026-12-28T15:53:12.546966479Z","released_from":"committed"}

$ curl -s -X POST localhost:8080/orders -d '{"customer_id":"c-demo","lines":[{"sku":"KB-ERGO-01","qty":1}]}'
{"id":"ord-000002","customer_id":"c-demo","lines":[{"sku":"KB-ERGO-01","qty":1,"unit_price_cents":15900}],"total_cents":15900,"status":"pending_payment","reservation_id":"res-000002","created_at":"2026-12-28T15:53:12.594998354Z","updated_at":"2026-12-28T15:53:12.594998354Z","refund_cents":0}

$ curl -s -X POST localhost:8080/orders/ord-000002/cancel
{"id":"ord-000002","customer_id":"c-demo","lines":[{"sku":"KB-ERGO-01","qty":1,"unit_price_cents":15900}],"total_cents":15900,"status":"cancelled","reservation_id":"res-000002","created_at":"2026-12-28T15:53:12.594998354Z","updated_at":"2026-12-28T15:53:12.611309652Z","cancelled_at":"2026-12-28T15:53:12.611309652Z","refund_cents":0}

$ kill %1    # stops run-local.sh; its trap stops both services and removes the temp build dir
$ curl -s localhost:8080/healthz || echo "8080 free"; curl -s localhost:8081/healthz || echo "8081 free"
8080 free
8081 free
$ git status --short solution   # nothing left behind (no .bin/)
```

同 SKU 两行（各 1 件）的订单 `pay` 后 `on_hand` 15 → 13；`cancel` 返回 200、`refund_cents` = 85800（= `total_cents`），库存回到 15；事件依次为 `created` / `paid` / `cancelled`；重复取消原样返回；预留单 `released`（`released_from: committed`，两行合并为 `qty: 2`）；未支付订单取消返回 `refund_cents: 0`（显式返回，未省略）。

## 6. `-race` 实跑：GitHub Actions

本机无 gcc，`-race` 路径在 GitHub Actions 上实跑（[`.github/workflows/ci.yml`](.github/workflows/ci.yml)）：

- run：<https://github.com/yy169/shopmesh-order-cancel-task/actions/runs/52318399391>，对应 commit **`b367294`**（本轮修改之前的上一版）。
- 三个 job 全部 success：`linux (1.22)`（go1.22.12）、`linux (1.23)`（go1.23.12）、`windows`（go1.23.12）。
- 日志中 `./verifier/run.sh solution` 输出 `== step 1/2: workspace vet + unit tests -race` 与 `== step 2/2: black-box verifier -race`（即解题者单测、验收器本身、以及经 `VERIFIER_BUILD_RACE=1` 编译的两个服务二进制都带 `-race`，并执行了服务日志的 `WARNING: DATA RACE` 扫描），参考解结果为 `ok  	shopmesh-verifier`；Linux job 中「initial workspace fails」步骤按要求失败（该步骤通过）。
- **注意：CI 的 `verifier self-check` 步骤（`JOBS=2 ./scripts/selfcheck.sh`）不使用 `-race`**；`-race` 只覆盖 `run.sh solution`（以及 Linux 上 `run.sh workspace`）这两步。
- 本文件对应的代码 commit `b4652d5` 推送后同样会由该 CI 检查（Linux go1.22 / go1.23 三条命令 + Windows 参考解验收）；其结果以 GitHub Actions 页面为准，本文件不预先声称。

## 7. 跨平台

验收器在 `runtime.GOOS == "windows"` 时给构建输出和启动路径都加 `.exe`。本机交叉编译：

```
$ (cd verifier && GOOS=windows GOARCH=amd64 go test -c -o v.test . && echo win-cross-ok && rm v.test)
win-cross-ok
```

## 附：Windows 实跑

- **独立复核者（非作者），commit `99ef2bf`**，Windows 11（10.0.26200）、`go1.26.2 windows/amd64`、Git Bash、git 2.55.0（`core.autocrlf=true`）、`CGO_ENABLED=0`，干净克隆：`./verifier/run.sh solution` exit 0（当时 26/26）；`./verifier/run.sh workspace` exit 1（F01–F17 失败，R01–R09 通过）；`./scripts/selfcheck.sh` exit 0（m01–m18 均被具名测试抓到，alt1 通过）；`solution.patch` 应用后与 `solution/` 无差异。原始输出由复核者保存，未在此转录。该次运行早于本轮修改，不覆盖 F18/F19 等新增测试。
- **GitHub Actions `windows` job（go1.23.12，带 `-race`），commit `b367294`：通过**（见 §6 的 run 链接）。
- macOS 未实跑。
