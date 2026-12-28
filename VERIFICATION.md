# 验证记录

以下全部为在仓库根目录真实运行的命令与原始输出（未删改），运行于 2026-12-28。

**对应 commit：`7533ff4`**（v3 的全部代码、验收器、变异体、文档都在这个 commit 里；之后的 commit 只新增/修改本文件）。所有路径均为相对仓库根目录的相对路径。

## 环境

```
$ go version
go version go1.23.4 linux/arm64
$ uname -srm
Linux 6.12.110+ aarch64
```

- 无数据库、无 Docker；两个服务纯内存，只依赖 Go 标准库。
- **本机没有 cgo/gcc，所以以下记录都没有启用 `-race`**。`verifier/run.sh` 在有 gcc 的环境会自动加 `-race`，此时解题者单测、验收器本身、以及验收器编译出的两个服务二进制（通过 `VERIFIER_BUILD_RACE=1` 传给 `TestMain`）都以 `-race` 编译；这条路径作者没有在本机实际跑过。
- **Windows / macOS 未实际运行**，只做了交叉编译（见 §5）。

## 1. 参考解通过（退出码 0）

```
$ ./verifier/run.sh solution; echo exit=$?
== go version: go version go1.23.4 linux/arm64
== workspace: solution
== step 1/2: workspace vet + unit tests 
?   	github.com/yy169/shopmesh/cmd/inventory-svc	[no test files]
?   	github.com/yy169/shopmesh/cmd/order-svc	[no test files]
?   	github.com/yy169/shopmesh/internal/httpx	[no test files]
ok  	github.com/yy169/shopmesh/internal/inventory	0.003s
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
ok  	shopmesh-verifier	5.116s
exit=0
```

同一 commit 上又连续运行两次 `./verifier/run.sh solution`，退出码均为 0（共 3 次全部通过）。

## 2. 初始 workspace 不通过（退出码 1）：17 项新功能全挂，9 项回归全过

验收器失败时会打印两个服务的日志尾部（见末尾）。

```
$ ./verifier/run.sh workspace; echo exit=$?
== go version: go version go1.23.4 linux/arm64
== workspace: workspace
== step 1/2: workspace vet + unit tests 
?   	github.com/yy169/shopmesh/cmd/inventory-svc	[no test files]
?   	github.com/yy169/shopmesh/cmd/order-svc	[no test files]
?   	github.com/yy169/shopmesh/internal/httpx	[no test files]
ok  	github.com/yy169/shopmesh/internal/inventory	0.003s
ok  	github.com/yy169/shopmesh/internal/order	0.004s
== step 2/2: black-box verifier 
=== RUN   TestF01_CancelPendingReleasesHold
    cancel_test.go:61: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF01_CancelPendingReleasesHold (0.00s)
=== RUN   TestF02_CancelPaidRestocksAndRefunds
    cancel_test.go:95: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF02_CancelPaidRestocksAndRefunds (0.00s)
=== RUN   TestF03_ShippedIsNotCancellable
    cancel_test.go:118: want HTTP 409, got 404: 404 page not found
--- FAIL: TestF03_ShippedIsNotCancellable (0.00s)
=== RUN   TestF04_CancelIsIdempotent
    cancel_test.go:137: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF04_CancelIsIdempotent (0.00s)
=== RUN   TestF05_ConcurrentCancelsReturnStockOnce
    cancel_test.go:181: paid=false: concurrent cancel #0 got HTTP 404
--- FAIL: TestF05_ConcurrentCancelsReturnStockOnce (0.00s)
=== RUN   TestF06_CancelledOrderIsTerminal
    cancel_test.go:197: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF06_CancelledOrderIsTerminal (0.00s)
=== RUN   TestF07_CancelValidation
    cancel_test.go:209: want error code "NOT_FOUND", got "": 404 page not found
--- FAIL: TestF07_CancelValidation (0.00s)
=== RUN   TestF08_InventoryOutageLeavesOrderUntouched
    cancel_test.go:250: want HTTP 502, got 404: 404 page not found
--- FAIL: TestF08_InventoryOutageLeavesOrderUntouched (0.00s)
=== RUN   TestF09_InventoryReleaseEndpoint
    cancel_test.go:279: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF09_InventoryReleaseEndpoint (0.00s)
=== RUN   TestF10_PayAndCancelRaceStaysConsistent
    cancel_test.go:358: round 0: cancel got HTTP 404: 404 page not found
--- FAIL: TestF10_PayAndCancelRaceStaysConsistent (0.20s)
=== RUN   TestF11_CancelInputRulesAndPrecedence
    cancel_test.go:384: want error code "NOT_FOUND", got "": 404 page not found
--- FAIL: TestF11_CancelInputRulesAndPrecedence (0.00s)
=== RUN   TestF12_ValidationBeforeNotCancellableBeforeInventory
    cancel_test.go:423: want HTTP 400, got 404: 404 page not found
--- FAIL: TestF12_ValidationBeforeNotCancellableBeforeInventory (0.00s)
=== RUN   TestF13_AlreadyCancelledIgnoresInventoryOutage
    cancel_test.go:449: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF13_AlreadyCancelledIgnoresInventoryOutage (0.00s)
=== RUN   TestF14_PayAnswerLostAfterCommit
    cancel_test.go:497: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF14_PayAnswerLostAfterCommit (0.00s)
=== RUN   TestF15_InventoryTimeout
    cancel_test.go:525: want HTTP 502, got 404: 404 page not found
--- FAIL: TestF15_InventoryTimeout (0.00s)
=== RUN   TestF16_CancelBodyMustBeJSONObject
    cancel_test.go:547: body null: want 400 VALIDATION_ERROR, got 404: 404 page not found
--- FAIL: TestF16_CancelBodyMustBeJSONObject (0.00s)
=== RUN   TestF17_CancelResultIsStored
    cancel_test.go:580: want HTTP 200, got 404: 404 page not found
--- FAIL: TestF17_CancelResultIsStored (0.00s)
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
2026/12/28 14:15:51 inventory-svc listening on 127.0.0.1:43251 (7 items)

---- order-svc log (tail) ----
2026/12/28 14:15:51 order-svc listening on 127.0.0.1:37593, inventory at http://127.0.0.1:44439

FAIL	shopmesh-verifier	1.322s
FAIL
exit=1
```

## 3. 验收器自检：每个错误实现都被具名测试抓到，另一种正确实现通过

`selfcheck.sh` 对每个变异体先 `git apply`、`go build ./...`、`go vet ./...`，再跑黑盒验收；只有「能编译 + 至少一个具名测试 `--- FAIL: TestXxx`」才算被抓，否则自检本身失败。变异补丁不改动任何 `_test.go`（不再删除测试文件）。下面用 `JOBS=3` 并行跑（默认 `JOBS=1` 顺序跑，结果相同、耗时更长）。

```
$ JOBS=3 ./scripts/selfcheck.sh; echo exit=$?
go: go version go1.23.4 linux/arm64
ok   initial workspace fails: TestF01_CancelPendingReleasesHold,TestF02_CancelPaidRestocksAndRefunds,TestF03_ShippedIsNotCancellable,TestF04_CancelIsIdempotent,TestF05_ConcurrentCancelsReturnStockOnce,TestF06_CancelledOrderIsTerminal,TestF07_CancelValidation,TestF08_InventoryOutageLeavesOrderUntouched,TestF09_InventoryReleaseEndpoint,TestF10_PayAndCancelRaceStaysConsistent,TestF11_CancelInputRulesAndPrecedence,TestF12_ValidationBeforeNotCancellableBeforeInventory,TestF13_AlreadyCancelledIgnoresInventoryOutage,TestF14_PayAnswerLostAfterCommit,TestF15_InventoryTimeout,TestF16_CancelBodyMustBeJSONObject,TestF17_CancelResultIsStored
ok   initial workspace passes all regression tests (TestR*)
ok   reference solution passes
ok   alt1-global-lock (correct alternative) passes
ok   m01-no-stock-release is caught by: TestF01_CancelPendingReleasesHold,TestF02_CancelPaidRestocksAndRefunds,TestF04_CancelIsIdempotent,TestF05_ConcurrentCancelsReturnStockOnce,TestF06_CancelledOrderIsTerminal,TestF08_InventoryOutageLeavesOrderUntouched,TestF10_PayAndCancelRaceStaysConsistent,TestF14_PayAnswerLostAfterCommit,TestF15_InventoryTimeout
ok   m02-release-not-idempotent is caught by: TestF09_InventoryReleaseEndpoint
ok   m03-shipped-cancellable is caught by: TestF03_ShippedIsNotCancellable,TestF12_ValidationBeforeNotCancellableBeforeInventory
ok   m04-no-order-lock is caught by: TestF10_PayAndCancelRaceStaysConsistent
ok   m05-no-refund is caught by: TestF02_CancelPaidRestocksAndRefunds,TestF04_CancelIsIdempotent,TestF08_InventoryOutageLeavesOrderUntouched,TestF10_PayAndCancelRaceStaysConsistent
ok   m06-ignore-inventory-error is caught by: TestF08_InventoryOutageLeavesOrderUntouched,TestF15_InventoryTimeout
ok   m07-validate-before-lookup is caught by: TestF11_CancelInputRulesAndPrecedence,TestF16_CancelBodyMustBeJSONObject
ok   m08-shipped-check-before-validation is caught by: TestF12_ValidationBeforeNotCancellableBeforeInventory
ok   m09-release-on-already-cancelled is caught by: TestF13_AlreadyCancelledIgnoresInventoryOutage
ok   m10-release-missing-reservation-id is caught by: TestF09_InventoryReleaseEndpoint
ok   m11-refund-cleared-on-repeat-cancel is caught by: TestF04_CancelIsIdempotent,TestF13_AlreadyCancelledIgnoresInventoryOutage
ok   m12-failed-release-touches-order is caught by: TestF08_InventoryOutageLeavesOrderUntouched,TestF15_InventoryTimeout
ok   m13-no-inventory-timeout is caught by: TestF15_InventoryTimeout
ok   m14-non-object-body-accepted is caught by: TestF16_CancelBodyMustBeJSONObject
ok   m15-cancel-fields-not-stored is caught by: TestF04_CancelIsIdempotent,TestF10_PayAndCancelRaceStaysConsistent,TestF11_CancelInputRulesAndPrecedence,TestF13_AlreadyCancelledIgnoresInventoryOutage,TestF16_CancelBodyMustBeJSONObject,TestF17_CancelResultIsStored
ok   m16-duplicate-sku-not-merged is caught by: TestR09_InventoryAndOrderContract
ok   m17-refund-from-inventory-state is caught by: TestF14_PayAnswerLostAfterCommit
ok   m18-release-before-cancellable-check is caught by: TestF03_ShippedIsNotCancellable,TestF12_ValidationBeforeNotCancellableBeforeInventory
selfcheck: all checks passed
exit=0
```

| 变异体 | 错误内容 | 抓到它的测试 |
|---|---|---|
| m01 | 取消时不调 release | F01 F02 F04 F05 F06 F08 F10 F14 F15 |
| m02 | release 不幂等（重复回补） | F09 |
| m03 | 已发货也能取消 | F03 F12 |
| m04 | 取消不加订单锁 | F10 |
| m05 | 已支付不退款 | F02 F04 F08 F10 |
| m06 | 忽略库存错误照样取消 | F08 F15 |
| m07 | 先校验请求体再查订单（404 被 400 顶掉） | F11 F16 |
| m08 | 先判断可否取消再校验请求体（409 顶掉 400） | F12 |
| m09 | 已取消订单也先调 release | F13 |
| m10 | release 响应缺 `reservation_id` | F09 |
| m11 | 重复取消返回 `refund_cents=0` | F04 F13 |
| m12 | 库存失败时仍改了订单 `updated_at` | F08 F15 |
| m13 | 调库存服务不设超时 | F15 |
| m14 | 接受 `null` 等非对象请求体 | F16 |
| m15 | 取消字段没存到订单上 | F04 F10 F11 F13 F16 F17 |
| m16 | inventory 不合并同 SKU 多行（超卖，回归） | R09 |
| m17 | 按库存实际释放来源决定退款，而不是订单状态 | F14 |
| m18 | 先调库存再判断可否取消 | F03 F12 |
| alt1 | 正确的另一种写法：全局锁 + 查表式回补 | 全部通过 |

另外单独验证：m04 连跑 3 次都被 F10 抓到（F10 由代理扣住先到者的库存应答，顺序是确定的）；alt1 连跑 2 次通过；参考解 `go test -shuffle=on` 连跑 2 次通过。

## 4. 手动启动与调用（参考解，干净环境）

先确认 8080/8081 上没有旧进程，再启动；结束时停掉 `run-local.sh`（它的 trap 会停掉两个服务），并确认端口已释放。

```
$ curl -s localhost:8080/healthz || echo "8080 free"; curl -s localhost:8081/healthz || echo "8081 free"
8080 free
8081 free
$ ./scripts/run-local.sh solution &
$ curl -s localhost:8080/healthz
{"service":"order","status":"ok"}

$ curl -s localhost:8081/items/MN-27-4K
{"sku":"MN-27-4K","name":"27-inch 4K monitor","on_hand":15,"reserved":0,"available":15}

$ curl -s -X POST localhost:8080/orders -d '{"customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":2}]}'
{"id":"ord-000001","customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":2,"unit_price_cents":42900}],"total_cents":85800,"status":"pending_payment","reservation_id":"res-000001","created_at":"2026-12-28T14:17:57.022849687Z","updated_at":"2026-12-28T14:17:57.022849687Z","refund_cents":0}

$ curl -s -X POST localhost:8080/orders/ord-000001/pay
{"id":"ord-000001","customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":2,"unit_price_cents":42900}],"total_cents":85800,"status":"paid","reservation_id":"res-000001","created_at":"2026-12-28T14:17:57.022849687Z","updated_at":"2026-12-28T14:17:57.033037534Z","refund_cents":0}

$ curl -s localhost:8081/items/MN-27-4K
{"sku":"MN-27-4K","name":"27-inch 4K monitor","on_hand":13,"reserved":0,"available":13}

$ curl -s -X POST localhost:8080/orders/ord-000001/cancel -d '{"reason":" damaged in transit ","source":"app"}'
{"id":"ord-000001","customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":2,"unit_price_cents":42900}],"total_cents":85800,"status":"cancelled","reservation_id":"res-000001","created_at":"2026-12-28T14:17:57.022849687Z","updated_at":"2026-12-28T14:17:57.058981447Z","cancel_reason":"damaged in transit","cancelled_at":"2026-12-28T14:17:57.058981447Z","refund_cents":85800}

$ curl -s localhost:8081/items/MN-27-4K
{"sku":"MN-27-4K","name":"27-inch 4K monitor","on_hand":15,"reserved":0,"available":15}

$ curl -s localhost:8080/orders/ord-000001/events
{"events":[{"type":"created","at":"2026-12-28T14:17:57.022849687Z"},{"type":"paid","at":"2026-12-28T14:17:57.033037534Z"},{"type":"cancelled","at":"2026-12-28T14:17:57.058981447Z"}],"order_id":"ord-000001"}

$ curl -s -X POST localhost:8080/orders/ord-000001/cancel -d '{"reason":"again"}'
{"id":"ord-000001","customer_id":"c-demo","lines":[{"sku":"MN-27-4K","qty":2,"unit_price_cents":42900}],"total_cents":85800,"status":"cancelled","reservation_id":"res-000001","created_at":"2026-12-28T14:17:57.022849687Z","updated_at":"2026-12-28T14:17:57.058981447Z","cancel_reason":"damaged in transit","cancelled_at":"2026-12-28T14:17:57.058981447Z","refund_cents":85800}

$ curl -s localhost:8081/reservations/res-000001
{"reservation_id":"res-000001","order_id":"ord-000001","lines":[{"sku":"MN-27-4K","qty":2}],"status":"released","created_at":"2026-12-28T14:17:57.022609569Z","updated_at":"2026-12-28T14:17:57.058798203Z","released_from":"committed"}

$ kill %1    # stops run-local.sh; its trap stops both services
$ curl -s localhost:8080/healthz || echo "8080 free"; curl -s localhost:8081/healthz || echo "8081 free"
8080 free
8081 free
```

`pay` 返回 200 `paid` 后 `on_hand` 15 → 13；`cancel` 返回 200、`refund_cents` = 85800（= `total_cents`），库存回到 15；事件依次为 `created` / `paid` / `cancelled`；重复取消原样返回；预留单 `released`（`released_from: committed`）。

## 5. 跨平台：交叉编译（未在 Windows / macOS 上实际运行）

验收器在 `runtime.GOOS == "windows"` 时给构建输出和启动路径都加 `.exe`。以下证明验收器测试二进制和参考解能为 Windows / macOS 编译：

```
$ (cd verifier && GOOS=windows GOARCH=amd64 go test -c -o verifier-windows-amd64.test . && echo ok && rm verifier-windows-amd64.test)
ok
$ (cd verifier && GOOS=darwin GOARCH=amd64 go test -c -o verifier-darwin-amd64.test . && echo ok && rm verifier-darwin-amd64.test)
ok
$ (cd verifier && GOOS=darwin GOARCH=arm64 go test -c -o verifier-darwin-arm64.test . && echo ok && rm verifier-darwin-arm64.test)
ok
$ (cd solution && GOOS=windows GOARCH=amd64 go vet ./... && GOOS=windows GOARCH=amd64 go build ./... && echo ok)
ok
```

## 附：Windows 实跑（独立复核者，2026-12-28）

在 Windows 11（10.0.26200）、`go1.26.2 windows/amd64`、Git Bash、git 2.55.0（`core.autocrlf=true`）、`CGO_ENABLED=0` 上，对 commit `99ef2bf` 的干净克隆运行：`./verifier/run.sh solution` exit 0（26/26）；`./verifier/run.sh workspace` exit 1（F01–F17 失败，R01–R09 通过）；`./scripts/selfcheck.sh` exit 0（m01–m18 均被具名测试抓到，alt1 通过）；`solution.patch` 应用后与 `solution/` 无差异。原始输出由复核者保存，未在此转录。之后的提交只改了：Windows 上临时目录清理（父进程关闭日志句柄、`Kill` 后 `Wait`）、`-race` 时扫描服务日志中的 `WARNING: DATA RACE` 并判失败、TASK.md 超时容差说明。`-race` 仍未在任何机器上实跑。
