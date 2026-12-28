# shopmesh · Go 微服务功能开发题：取消订单并回补库存

一道完整的「Go 微服务 · 功能开发 · 中等」评测题，包含：

| 目录 / 文件 | 内容 |
|---|---|
| [`TASK.md`](TASK.md) | 交给解题者的任务说明（需求、接口、状态表、验收方式） |
| [`workspace/`](workspace) | 初始 workspace：order-svc + inventory-svc 两个可运行的服务、业务种子数据、既有单元测试；**不含**取消功能 |
| [`solution/`](solution) · [`solution.patch`](solution.patch) | 参考解（完整代码树，以及相对 `workspace/` 的补丁） |
| [`verifier/`](verifier) | 验收器：黑盒 HTTP 测试（11 项新功能 + 8 项回归），自带种子数据、故障注入代理 |
| [`verifier/mutants/`](verifier/mutants) | 验收器自检用：7 个「错误实现」补丁 + 1 个「另一种正确实现」补丁 |
| [`scripts/selfcheck.sh`](scripts/selfcheck.sh) | 一键检查验收器本身：初始失败、参考解通过、错误实现全被抓、另一正确实现通过 |
| [`scripts/run-local.sh`](scripts/run-local.sh) | 本地启动两个服务手动调试 |
| [`VERIFICATION.md`](VERIFICATION.md) | 真实运行的命令与原始输出、环境版本 |
| [`SOURCES_AND_LICENSE.md`](SOURCES_AND_LICENSE.md) · [`LICENSE`](LICENSE) | 来源与授权说明 |

## 环境

- 只需要 Go ≥ 1.22（已用 go1.23.4 linux/arm64 验证），无数据库、无 Docker、无第三方依赖，离线可跑。
- 两个服务都是纯内存存储，每次启动从 JSON 种子数据重建，结果可稳定复现。

## 快速开始

```bash
# 验收参考解（应全部通过，退出码 0）
./verifier/run.sh solution

# 验收初始 workspace（应失败：11 项新功能测试不过，8 项回归测试通过）
./verifier/run.sh workspace

# 检查验收器本身
./scripts/selfcheck.sh

# 手动玩
./scripts/run-local.sh solution
curl -s -X POST localhost:8080/orders -d '{"customer_id":"c1","lines":[{"sku":"MN-27-4K","qty":2}]}'
curl -s -X POST localhost:8080/orders/ord-000001/cancel -d '{"reason":"changed mind"}'
```

## 验收器设计

- **黑盒**：从被测 workspace `go build` 两个服务，用 `verifier/fixtures/` 里的种子数据（不读被测目录里的数据）在随机端口启动，只通过 HTTP 交互。库存状态一律直接向 inventory-svc 查询，不信任 order-svc 的自述。
- **故障注入**：order-svc 经过验收器内置的反向代理访问 inventory-svc，测试可让代理返回 503、直接断开连接或加延迟，用来检查「库存失败时订单不变」和并发竞态。
- **覆盖**

| 测试 | 检查点 |
|---|---|
| F01 | 取消未支付订单：释放占用、字段齐全、预留单变 `released` |
| F02 | 取消已支付订单：回补 `on_hand`、`refund_cents` = 总额、事件顺序 |
| F03 | 已发货不可取消：409，订单和库存不变、无事件 |
| F04 | 重复取消幂等：原样返回，库存只回补一次，只有一个事件 |
| F05 | 25 个并发取消（未支付/已支付各一轮）：全部 200，库存只回补一次 |
| F06 | 取消后不可支付/发货；释放的库存可再次被下单 |
| F07 | 404、原因超长（按字符计）、坏 JSON、无请求体 |
| F08 | 库存服务 503 / 断连：502，订单不变；恢复后重试成功且只回补一次 |
| F09 | inventory `release` 接口：active/committed 两种回补、幂等、释放后 commit 409、404 |
| F10 | 支付与取消并发（加延迟扩大竞态窗口）：支付成功必退款，库存一致 |
| F11 | 判定顺序（不存在优先 404、已取消优先原样 200）、reason 去空白后计数、忽略未知字段、拒绝 JSON 后多余内容 |
| R01–R08 | 既有行为回归：健康检查、定价与预留、全有或全无、支付扣减、发货与事件、校验、按客户查询、下单时库存不可用 |

- **区分度**：`scripts/selfcheck.sh` 证明 7 个典型错误实现（不回补库存、回补不幂等、已发货可取消、无订单锁、不退款、忽略库存错误、先校验请求体再查订单）各自至少挂一项；而换一种写法的正确实现（全局锁 + 不同的回补写法）照样通过。验收只看状态码、错误码和业务字段，不比对错误文案、时间戳或多余字段。
