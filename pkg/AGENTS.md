# pkg/AGENTS.md — 可复用基础设施

**红线：`pkg/*` 禁止 import `mod/*`**（依赖方向只能 mod→pkg）。各 kit 的一句话职责见根 AGENTS.md 的 Layout 地图；深度规范就近取：`pkg/service/sqlkit/AGENTS.md`、`pkg/service/tokenkit/AGENTS.md`。

## 新增 kit / 配置键家族接线清单

1. 配置键 const 放 `pkg/cli/configkey/<family>.go`（每个键族一个文件）。
2. cobra flag 绑定在 `pkg/cli/bind.go`。
3. 读取一律 `configkit.GetString/GetInt/GetBool(key, default...)` — **禁止直接读 viper**。
4. agent 系新配置项放 `pkg/cli/configkey/agent.go`、`ragflow.go`、`mcp.go`（全部可选、留空安全降级）。
5. 在根 AGENTS.md 的 Config 键族登记一行（地图与实现同步腐烂）。
