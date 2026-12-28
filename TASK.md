# 任务：为 shopmesh 订单服务实现「取消订单并回补库存」

> English summary: add order cancellation to a two-service Go system (order-svc +
> inventory-svc). Cancelling must give stock back exactly once, refund paid orders,
> refuse shipped orders, stay idempotent and race-safe, and leave the order untouched
> when inventory-svc is down. All existing behaviour must keep working.

> 包结构：本仓库同时含初始代码 `workspace/`（解题者在这里改）、参考解 `solution/` 和验收器 `verifier/`。交给解题者时只给本文件和 `workspace/`；验收时对解题者改好的目录运行 `./verifier/run.sh <目录>`。

## 背景

`workspace/` 是一个小型电商后端，由两个 Go 微服务组成，只用标准库（Go ≥ 1.22），通过 HTTP 互相调用：

| 服务 | 默认地址 | 职责 |
|---|---|---|
| `cmd/inventory-svc` | `:8081` | 商品库存（`on_hand` 实物库存、`reserved` 已占用）、预留单（reservation）生命周期 |
| `cmd/order-svc` | `:8080` | 下单定价、支付、发货、订单事件流；通过 `INVENTORY_URL` 调用库存服务 |

现有流程：

1. `POST /orders` → order-svc 按价目表（`data/catalog.json`）定价，调用 inventory-svc `POST /reservations` 整单预留（全有或全无），订单状态 `pending_payment`。
2. `POST /orders/{id}/pay` → 调 `POST /reservations/{rid}/commit`，库存从 `reserved` 转为真正扣减 `on_hand`，订单 `paid`。
3. `POST /orders/{id}/ship` → `paid` → `shipped`。
4. `GET /orders/{id}/events` 返回事件流 `created` / `paid` / `shipped`。

错误统一为 `{"error":{"code":"...","message":"..."}}`。

运营反馈：用户下单后想取消，客服只能手工改库存，经常改错（少回补、重复回补）。

## 你要实现的功能

### 1. inventory-svc：`POST /reservations/{id}/release`

把一张预留单「撤销」，并且**只回补一次**库存：

| 预留单当前状态 | 效果 | 新状态 |
|---|---|---|
| `active`（未支付，库存仅占用） | `reserved -= qty` | `released` |
| `committed`（已支付，库存已扣减） | `on_hand += qty` | `released` |
| `released` | 无变化（幂等），照常返回 200 | `released` |

- 成功返回 `200` 和预留单 JSON（至少含 `reservation_id`、`status`）。
- 不存在 → `404 NOT_FOUND`。
- 已 `released` 的预留单再 `commit` → `409 INVALID_STATE`，且库存不变。

### 2. order-svc：`POST /orders/{id}/cancel`

请求体可选：`{"reason": "..."}`；可以没有请求体。

| 订单当前状态 | 结果 |
|---|---|
| `pending_payment` | 200，释放预留，`refund_cents = 0` |
| `paid` | 200，回补库存，`refund_cents = total_cents` |
| `cancelled` | 200，**原样返回**（不改 `cancelled_at`、`cancel_reason`，不再回补，不再记事件） |
| `shipped` | `409 ORDER_NOT_CANCELLABLE`，订单与库存都不变 |
| 不存在 | `404 NOT_FOUND` |

成功后订单 JSON 必须包含：

- `status: "cancelled"`
- `cancel_reason`：去掉首尾空白后的原因（未提供可为空/省略）
- `cancelled_at`：RFC 3339 时间
- `refund_cents`：整数（未支付为 0，已支付为订单总额）

并在事件流里追加**恰好一个** `cancelled` 事件。

请求体与校验：

- 请求体是可选的 JSON 对象，**忽略未知字段**（如 `{"reason":"x","source":"app"}` 照常处理）；JSON 不合法或对象后面还有多余内容 → `400 VALIDATION_ERROR`。
- `reason` 先去掉首尾空白，**按去掉后的 Unicode 字符数**计，最多 200 个字符；超出 → `400 VALIDATION_ERROR`，订单不变。

判定顺序（多个条件同时成立时按此优先）：

1. 订单不存在 → `404 NOT_FOUND`（不看请求体）
2. 订单已是 `cancelled` → `200` 原样返回（不看请求体）
3. 请求体不合法 / `reason` 超长 → `400 VALIDATION_ERROR`
4. 订单不可取消（如 `shipped`）→ `409 ORDER_NOT_CANCELLABLE`
5. 调用 inventory-svc 释放库存，失败 → `502 INVENTORY_UNAVAILABLE`

可靠性要求：

- **先确认库存回补成功，再改订单。** inventory-svc 不可达、超时或返回 5xx 时，返回 `502 INVENTORY_UNAVAILABLE`，订单保持原状态，不记 `cancelled` 事件；恢复后重试取消可以成功，且库存只回补一次。
- **并发安全。** 同一订单同时收到多个取消请求，全部返回 200，库存只回补一次、只记一个事件。支付与取消并发时，最终结果必须自洽：如果支付请求返回了 200，订单被取消时 `refund_cents` 必须等于总额；如果支付失败，则不退款。
- 已取消订单再 `pay` / `ship` → `409 INVALID_STATE`。
- 是否退款只看订单状态：订单处于 `paid` 才算已付款。若某次 `pay` 返回了错误（例如 502），订单仍是 `pending_payment`，之后取消时 `refund_cents = 0`；库存侧按预留单当时的实际状态回补（`active` 释放占用、`committed` 回补实物），保证库存账与 inventory-svc 一致。

### 3. 不能破坏的既有行为

健康检查、下单定价、整单预留（库存不足时不留下部分占用）、支付、发货、事件流、按客户查询、各类校验错误码、下单时库存服务不可用返回 502 且不落单——全部保持不变。`workspace` 自带的单元测试必须继续通过。

## 约束

- 只用 Go 标准库，不要引入第三方依赖，不要改 `go.mod` 的 module 路径。
- 两个服务的启动方式、环境变量（`ORDER_ADDR`、`INVENTORY_ADDR`、`INVENTORY_URL`、`CATALOG_FILE`、`INVENTORY_FILE`）和已有接口保持不变。
- 数据保存在内存中即可。

## 怎样算完成

```bash
./verifier/run.sh <你改好的 workspace 目录>      # 退出码 0 即通过
```

（本仓库里的 `workspace/` 是初始版，直接跑会失败；`./verifier/run.sh solution` 是参考解，会通过。）

验收脚本会从你的 `workspace` 编译两个服务、用验收方自己的种子数据在随机端口启动，并只通过 HTTP 黑盒检查（库存一律直接向 inventory-svc 查询），所以只改单元测试、写死返回值或只改一个服务都过不了。
