# 任务：为 shopmesh 订单服务实现「取消订单并回补库存」

> English summary: add order cancellation to a two-service Go system (order-svc +
> inventory-svc). Cancelling must give stock back exactly once, refund paid orders,
> refuse shipped orders, stay idempotent and race-safe, and leave the order untouched
> when inventory-svc is down. All existing behaviour must keep working.

> 包结构：本仓库同时含初始代码 `workspace/`（解题者在这里改）、参考解 `solution/` 和验收器 `verifier/`。**解题者只拿到本文件和 `workspace/`**；`verifier/` 与 `solution/` 对解题者隐藏，由验收方对解题者改好的目录运行隐藏的验收器（见文末「怎样算完成」）。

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
| `cancelled` | 200，**原样返回**（不改 `cancelled_at`、`cancel_reason`、`refund_cents`、`updated_at`，不再回补，不再记事件） |
| `shipped` | `409 ORDER_NOT_CANCELLABLE`，订单与库存都不变 |
| 不存在 | `404 NOT_FOUND` |

成功后订单 JSON 必须包含（这些字段要**保存在订单上**：之后 `GET /orders/{id}`、`GET /orders?customer_id=...` 和重复取消返回的都是同样的值）：

- `status: "cancelled"`
- `cancel_reason`：去掉首尾空白后的原因（未提供时可为空字符串或省略）
- `cancelled_at`：RFC 3339 时间（非空）
- `refund_cents`：整数（未支付为 0，已支付为订单总额）；**不可省略**，未支付时也必须显式返回 `0`（不要用 `omitempty`）

并在事件流里追加**恰好一个** `cancelled` 事件。

请求体与校验：

- 请求体可以为空；不为空时必须是**一个 JSON 对象**，**忽略未知字段**（如 `{"reason":"x","source":"app"}` 照常处理）。以下都 → `400 VALIDATION_ERROR`：JSON 不合法、对象后面还有多余内容、请求体不是对象（如 `null`、`[]`、`"文本"`、`123`）、`reason` 不是字符串（如 `{"reason":123}`）。`"reason": null` 视同未提供。
- `reason` 先去掉首尾空白，再按 **Unicode 码点数（即 Go 的 rune 数，`utf8.RuneCountInString`）** 计，最多 200；超出 → `400 VALIDATION_ERROR`，订单不变。（例：`"e\u0301"` 显示为 1 个字符，但算 2 个码点。）

判定顺序（多个条件同时成立时按此优先）：

1. 订单不存在 → `404 NOT_FOUND`（不看请求体）
2. 订单已是 `cancelled` → `200` 原样返回（不看请求体）
3. 请求体不合法 / `reason` 超长 → `400 VALIDATION_ERROR`
4. 订单不可取消（如 `shipped`）→ `409 ORDER_NOT_CANCELLABLE`
5. 调用 inventory-svc 释放库存，失败 → `502 INVENTORY_UNAVAILABLE`

可靠性要求：

- **先确认库存回补成功，再改订单。** inventory-svc 不可达、超时或返回 5xx 时，返回 `502 INVENTORY_UNAVAILABLE`，订单**整单保持原样**（`status`、`cancel_reason`、`cancelled_at`、`refund_cents`、`updated_at` 都不变），不记 `cancelled` 事件；恢复后重试取消可以成功，且库存只回补一次。
- **调用 inventory-svc 的超时必须 ≤ 3 秒**：库存服务迟迟不应答时，取消请求应在约 3 秒内返回 `502 INVENTORY_UNAVAILABLE`，订单不变（验收器给调度与网络留了容差：库存服务 5 秒不应答时，要求 4.5 秒内收到 502）。
- **并发安全。** 同一订单同时收到多个取消请求，全部返回 200，库存只回补一次、只记一个事件。支付与取消并发时，最终结果必须自洽：如果支付请求返回了 200，订单被取消时 `refund_cents` 必须等于总额；如果支付失败，则不退款。
- 已取消订单再 `pay` / `ship` → `409 INVALID_STATE`。
- 是否退款只看订单状态：订单处于 `paid` 才算已付款。若某次 `pay` 返回了错误（例如 502，哪怕 inventory-svc 其实已经 commit、只是应答丢了），订单仍是 `pending_payment`，之后取消时 `refund_cents = 0`；库存侧按预留单当时的实际状态回补（`active` 释放占用、`committed` 回补实物），保证库存账与 inventory-svc 一致、只回补一次。（若你的实现在应答丢失时重试并让 `pay` 返回 200，订单就是 `paid`，取消时退全款，同样算对。）

### 3. 不能破坏的既有行为

健康检查、下单定价、整单预留（库存不足时不留下部分占用；同一 SKU 多行按合计数量预留）、同一 `order_id` 重复预留返回原预留单（200）、`GET /items` 列表、支付、发货、事件流、按客户查询、各类校验错误码（含 `POST /orders` 拒绝未知字段）、下单时库存服务不可用返回 502 且不落单——全部保持不变。`workspace` 自带的单元测试必须继续通过，且 `go vet ./...` 无报错。

## 约束

- 只用 Go 标准库，不要引入第三方依赖，不要改 `go.mod` 的 module 路径。
- 两个服务的启动方式、环境变量（`ORDER_ADDR`、`INVENTORY_ADDR`、`INVENTORY_URL`、`CATALOG_FILE`、`INVENTORY_FILE`）和已有接口保持不变。
- 数据保存在内存中即可。

## 怎样算完成

验收方会对你改好的目录运行隐藏的验收器（你拿不到它，下面是验收方执行的命令）：

```bash
./verifier/run.sh <解题者改好的 workspace 目录>      # 退出码 0 即通过
```

它依次做两件事：

1. 在你的目录里运行 `go vet ./...` 和 `go test ./...`（你自带的单元测试，有 gcc 时加 `-race`）——都必须通过；
2. 从你的目录编译两个服务、用验收方自己的种子数据在随机端口启动，只通过 HTTP 黑盒检查本文件写明的全部行为（新功能 + 既有行为回归；库存一律直接向 inventory-svc 查询；验收器在两个服务之间插入代理来模拟库存服务故障、超时和应答丢失）。

所以只改单元测试、删改自带测试、写死返回值或只改一个服务都过不了。
