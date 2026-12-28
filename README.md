# shopmesh · Go 微服务功能开发题：取消订单并回补库存

一道完整的「Go 微服务 · 功能开发 · 中等」评测题，包含：

| 目录 / 文件 | 内容 |
|---|---|
| [`TASK.md`](TASK.md) | 交给解题者的任务说明（需求、接口、状态表、判定顺序、验收方式）。**解题者只拿到 `TASK.md` + `workspace/`**，其余目录由验收方保留 |
| [`workspace/`](workspace) | 初始 workspace：order-svc + inventory-svc 两个可运行的服务、业务种子数据、既有单元测试；**不含**取消功能 |
| [`solution/`](solution) · [`solution.patch`](solution.patch) | 参考解（完整代码树，以及相对 `workspace/` 的补丁） |
| [`verifier/`](verifier) | 验收器（对解题者隐藏）：黑盒 HTTP 测试（19 项新功能 + 9 项回归），自带种子数据、故障注入代理 |
| [`verifier/mutants/`](verifier/mutants) | 验收器自检用：18 个「错误实现」补丁 + 1 个「另一种正确实现」补丁（相对 `solution/`，不改动任何 `_test.go`） |
| [`scripts/selfcheck.sh`](scripts/selfcheck.sh) | 一键检查验收器本身：初始失败、参考解通过、错误实现全被抓、另一正确实现通过 |
| [`scripts/run-local.sh`](scripts/run-local.sh) | 本地启动两个服务手动调试 |
| [`VERIFICATION.md`](VERIFICATION.md) | 真实运行的命令与原始输出、环境版本、对应 commit |
| [`.github/workflows/ci.yml`](.github/workflows/ci.yml) | GitHub Actions：Linux（Go 1.22 / 1.23）跑三条命令，Windows 跑参考解验收 |
| [`SOURCES_AND_LICENSE.md`](SOURCES_AND_LICENSE.md) · [`LICENSE`](LICENSE) | 来源与授权说明 |

## 环境

- `verifier/run.sh`：需要 **bash + Go ≥ 1.22**。无数据库、无 Docker、无第三方依赖，离线可跑。
- `scripts/selfcheck.sh`：另需 **git**（`git apply` 打变异补丁）、**grep**、**awk**（还用到 coreutils 的 `cp`/`mktemp`/`sed`）。`JOBS=N` 可并行跑 N 个变异体（需 bash ≥ 4.3）。
- 有 cgo + gcc 时 `run.sh` 自动启用 `-race`：解题者单测、验收器本身和被测的两个服务二进制都以 `-race` 编译。
- **实际验证平台**：Linux arm64（go1.23.4），见 [`VERIFICATION.md`](VERIFICATION.md)。Windows：验收器已处理 `.exe` 后缀，并已在 Linux 上用 `GOOS=windows go test -c` 交叉编译通过（macOS 同样交叉编译通过），并已由独立复核者在 Windows 11 + go1.26.2 上对 commit `99ef2bf` 实跑三条命令通过；GitHub Actions（Linux go1.22 / go1.23 与 Windows go1.23，`run.sh` 均带 `-race`）在 commit `b367294` 上通过（见 VERIFICATION.md；macOS 未实跑）；Windows 请在 Git Bash 下运行，CI 里配了 windows-latest 任务。
- 两个服务都是纯内存存储，每次启动从 JSON 种子数据重建，结果可稳定复现。
- 本题为后端 API，无 UI 交互；性能不作硬指标；并发正确性由 F05（25 路并发取消）、F10（支付/取消竞态，顺序由代理确定）和 F18（直接对 inventory-svc 并发 release、commit 与 release 并发）覆盖，有 gcc 时再加 `-race`。注意：去掉 `inventory.Store.Release` 锁这类错误在不开 `-race` 时不一定稳定触发数值错乱，因此没有为它加变异体；有 gcc 时由 `-race` 兜底。

## 快速开始

```bash
# 验收参考解（应全部通过，退出码 0）
./verifier/run.sh solution

# 验收初始 workspace（应失败：19 项新功能测试不过，9 项回归测试通过）
./verifier/run.sh workspace

# 检查验收器本身
./scripts/selfcheck.sh

# 参考解补丁：在 workspace 的一个副本里应用，结果与 solution/ 一致
cp -r workspace ws-copy && (cd ws-copy && git apply -p1 ../solution.patch) && diff -r ws-copy solution && rm -rf ws-copy

# 手动玩（先确认 8080/8081 上没有旧进程）
./scripts/run-local.sh solution
curl -s -X POST localhost:8080/orders -d '{"customer_id":"c1","lines":[{"sku":"MN-27-4K","qty":2}]}'
curl -s -X POST localhost:8080/orders/ord-000001/cancel -d '{"reason":"changed mind"}'
```

## 验收器设计

- **黑盒**：从被测 workspace `go build` 两个服务，用 `verifier/fixtures/` 里的种子数据（不读被测目录里的数据）在随机端口启动，只通过 HTTP 交互。库存状态一律直接向 inventory-svc 查询，不信任 order-svc 的自述。
- **故障注入**：order-svc 经过验收器内置的反向代理访问 inventory-svc，测试可让代理返回 503、直接断开、**转发后丢弃应答**（库存已变、order-svc 收不到；另有只对下一次匹配请求生效、之后自动恢复的一次性版本，使「自动重试」的正确实现也能通过）、延迟 5 秒（超时），或把某个请求的应答扣住、以确定「支付 / 取消谁先到库存服务」。
- **不依赖解题者的单测**：`run.sh` 第 1 步会跑解题者自带的测试，但关键既有行为（预留幂等、同 SKU 合并、`GET /items`、`GET /reservations/{id}` 404、`POST /orders` 拒绝未知字段）在验收器自己的 R09 里再测一遍，删改自带测试无法绕过。
- **失败时打印两个服务的日志尾部**，方便排查。
- **覆盖**

| 测试 | 检查点 |
|---|---|
| F01 | 取消未支付订单：释放占用、字段齐全（`refund_cents` 显式为 0）、`cancelled_at` 为 RFC 3339、预留单变 `released`、事件精确为 `created`/`cancelled` 且 `cancelled` 事件 `at` 为非零 RFC 3339 |
| F02 | 取消已支付订单（同 SKU 两行）：回补 `on_hand`、`refund_cents` = 总额、预留单变 `released`、事件精确为 `created`/`paid`/`cancelled` 且 `cancelled` 事件 `at` 为非零 RFC 3339 |
| F03 | 已发货不可取消：409，订单和库存不变、无事件 |
| F04 | 重复取消幂等：原样返回（`cancel_reason`/`cancelled_at`/`refund_cents`/`updated_at` 都不变），库存只回补一次，只有一个事件 |
| F05 | 25 个并发取消（未支付/已支付各一轮）：全部 200，库存只回补一次 |
| F06 | 取消后不可支付/发货；释放的库存可再次被下单 |
| F07 | 404、原因超长（按字符计）、坏 JSON、无请求体 |
| F08 | 库存服务 503 / 断连（未支付、已支付各一轮）：502，整单不变、库存不变；恢复后重试成功且只回补一次 |
| F09 | inventory `release` 接口：active/committed 两种回补、幂等、响应含 `reservation_id`+`status`、释放后 commit 409、404 |
| F10 | 支付与取消并发：代理扣住先到者的库存应答，确定性地覆盖「支付先到」「取消先到」两种顺序；支付成功必退款，库存一致 |
| F11 | 判定顺序（不存在优先 404、已取消优先原样 200）、reason 去空白后计数、忽略未知字段、拒绝 JSON 后多余内容 |
| F12 | 判定顺序 3>4>5：已发货 + 坏请求体 → 400；已发货 + 库存服务故障 → 409（不是 502） |
| F13 | 判定顺序 2>5：已取消订单在库存服务故障时再取消，仍 200 原样返回 |
| F14 | `pay` 时库存已 commit 但应答丢失（一次性丢应答，重试可成功）：接受 pay 200（退全款）或 502（订单仍未支付、退 0），库存精确回到原值且只回补一次 |
| F15 | 库存服务 5 秒不应答：取消在 4.5 秒内返回 502，订单不变；之后重试成功 |
| F16 | 请求体必须是 JSON 对象：`null`/`true`/`[]`/字符串/数字/`{"reason":123}`/`{"reason":{}}`/`{"reason":true}`/两个对象拼接 → 400；按码点计长；`"reason": null` 视同未提供；纯空白 reason → 200、`cancel_reason` 为 `""` |
| F17 | 取消结果落在订单上：`GET /orders/{id}` 与按客户列表返回同样的取消字段 |
| F18 | 直接对 inventory-svc 并发：同一预留单（active、committed 各 3 轮）20 路并发 `release` 全部 200 且含 `reservation_id`+`status=released`、库存只回补一次；同一 active 预留单并发 `commit` + `release`（10 轮）无 5xx、最终 `released`、库存回到初值且不为负 |
| F19 | 取消时库存已 release 但应答丢失（一次性丢应答；未支付、已支付各一轮）：接受 502（整单不变、无事件，客户端重试后 200）或直接 200（实现自行重试）；最终 `cancelled`、`refund_cents` 正确、恰好 1 个事件、库存只回补一次 |
| R01–R08 | 既有行为回归：健康检查、定价与预留、全有或全无、支付扣减、发货与事件、校验、按客户查询、下单时库存不可用 |
| R09 | 既有契约（不依赖解题者单测）：`GET /items`、预留按 `order_id` 幂等（200 同一预留单）、同 SKU 多行合计、`GET /reservations/{id}` 及 404、`commit` 扣减且重复 `commit` 幂等（不重复扣）、不存在的预留单 `commit` 404、`POST /orders` 未知字段 400 |

- **区分度**：`scripts/selfcheck.sh` 证明 18 个典型错误实现各自至少被一项**具名**黑盒测试抓到（变异体必须先能编译、通过 `go vet`；编译失败或没有具名测试失败都算自检失败，杜绝「假抓」），而换一种写法的正确实现（全局锁 + 不同的回补写法）照样通过。验收只看状态码、错误码和业务字段，不比对错误文案、不校验时间戳的具体取值、不管多余字段；但会检查 `cancelled_at` 是 RFC 3339，且幂等重复取消返回的 `cancelled_at` 与首次一致。
