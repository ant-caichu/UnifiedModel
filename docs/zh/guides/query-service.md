# Query Service 指南

English: [Query Service Guide](../../en/guides/query-service.md)

Query Service 是 UModel 定义、实体、关系、拓扑和 EntitySet 调用规划的唯一公共读取路径。它接受以 `.umodel`、`.entity_set`、`.entity`、`.topo` 或 `.runbook_set` 开头的 SPL 字符串。


## 为什么读取统一走 Query Service

UModel 不暴露分散的公共读取 API，例如 entity lookup、relation lookup、graph traversal 或 model search endpoint。统一读取面让 CLI、Web UI、REST API、MCP tools 和 SDK 保持一致。

## 入口

REST：

```http
POST /api/v1/query/{workspace}/execute
POST /api/v1/query/{workspace}/explain
```

CLI：

```bash
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".umodel | limit 5"
go run ./cmd/umctl --addr http://localhost:8080 query explain demo ".umodel | limit 5"
```

Agent tool：

```bash
go run ./cmd/umctl --addr http://localhost:8080 agent tool demo query_spl_execute '{"query":".umodel | limit 5"}'
```

## `.umodel`

读取 UModel 定义：

```bash
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".umodel with(kind='entity_set') | sort name | limit 20"
```

常见读取：

- 列出 EntitySet。
- 查看 metric、log、trace、event、storage、link 定义。
- 支撑 Web UI Explorer 的图/表视图。

## `.entity`

读取运行时实体：

```bash
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".entity with(domain='devops', name='devops.service', query='checkout') | project __entity_id__,display_name | limit 20"
```

Agent 和 REST 调用方可以把命名参数绑定到 `with(...)` filters 和 `where` predicates：

```json
{
  "query": ".entity with(domain='devops', name='devops.service', query=$query) | limit 20",
  "parameters": {
    "query": "checkout"
  }
}
```

## `.entity_set`

`.entity_set` 用于处理 EntitySet 方法调用，返回与 UModel Assistant 一致的响应数据。元信息/发现类方法返回 `responseType=2` 以及 `header`/`data`；查询规划类方法返回 `responseType=1`，并在 `query` 字段中给出下游查询计划。

```bash
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".entity_set with(domain='devops', name='devops.service', ids=['10000000000000000000000000000101']) | entity-call __list_method__()"
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".entity_set with(domain='devops', name='devops.service') | entity-call list_data_set(['metric_set', 'log_set', 'event_set'], true)"
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".entity_set with(domain='platform', name='platform.service') | entity-call list_skills()"
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".entity_set with(domain='platform', name='platform.service') | entity-call list_knowledge(['platform@runbook_set@platform.service.ops@knowledge@retry_storm_pattern'], true)"
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".entity_set with(domain='devops', name='devops.service', ids=['10000000000000000000000000000101']) | entity-call get_logs('devops', 'devops.log.service', query='level = \"ERROR\"')"
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".entity_set with(domain='devops', name='devops.service', ids=['10000000000000000000000000000101']) | entity-call get_metrics('devops', 'devops.metric.service', 'request_count', step='30s')"
```

`domain` 和 `name` 是必填 filter；`ids` 可作为 EntitySet 调用上下文。当前支持的方法是 `__list_method__`、`list_data_set`（兼容 `list_dataset` 别名）、`list_skills`（兼容 `list_skill` 别名）、规范方法 `list_knowledge`、`get_logs`（兼容 `get_log` 别名）、`get_metrics`（兼容 `get_metric` 别名）和 `get_events`（兼容 `get_event` 别名）；方法参数按 UModel Assistant 的签名校验。`get_logs`、`get_metrics` 和 `get_events` 会解析基础 SPL where 语法，按 `data_link.fields_mapping` 映射 EntitySet 字段，按 `storage_link.fields_mapping` 映射 DataSet 字段，并只返回翻译后的存储查询计划，不直接查询存储。

当直接且当前可见的 `runbook_link` 指向包含对应内容的 RunbookSet 时，`__list_method__()` 会分别公开 `list_skills` 与 `list_knowledge`。使用 `list_skills()` 或 `list_knowledge()` 获取摘要，把第二个参数设为 `true` 可按精确 ID 加载详情。规范 ID 分别是 `<runbook_domain>@runbook_set@<runbook_name>@skills@<skill_name>` 与 `<runbook_domain>@runbook_set@<runbook_name>@knowledge@<knowledge_name>`。请求携带的实体数据会参与 `runbook_link.filter_by_entity`；没有对应能力时返回空表。Query Service 只返回定义，不解释 `SKILL.md` 或 Knowledge、不下载 `skill_url`/`content_url`，也不执行工具。本阶段不加入 `list_tools`；选择、工具 Schema、授权和执行仍由 Runtime 负责。

### 查询事件集

`get_events` 方法从关联到 EntitySet 的 EventSet 中查询事件数据。它返回后端存储（HTTP API、数据库等）的查询计划。

```bash
# 查询服务的运维活动
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".entity_set with(domain='devops', name='devops.service', ids=['10000000000000000000000000000101']) | entity-call get_events('devops', 'devops.event.ops_activity', start_time='2026-10-01T00:00:00Z', end_time='2026-10-20T23:59:59Z')"

# 按平台和场景过滤
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".entity_set with(domain='devops', name='devops.service') | entity-call get_events('devops', 'devops.event.ops_activity', query='platform = \"aliyun\" and scenario = \"config_change\"')"
```

该方法接受以下参数：
- `domain`、`name`（必填）：EventSet 的域和名称
- `start_time`、`end_time`：时间范围过滤（ISO 8601 或时间戳）
- `query`：SPL where 语法，用于过滤事件字段（例如 `platform = 'aliyun' and scenario = 'config_change'`）
- `storage_domain`、`storage_name`、`storage_kind`：存储选择提示

与 `get_metrics` 和 `get_logs` 一样，`get_events` 返回查询计划。调用方在后端存储上执行该计划。对于 HTTP API 存储，计划包含获取事件数据所需的 URL、方法、查询参数和头部信息。

## `.topo`

读取运行时拓扑关系：

```bash
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".topo | graph-call getDirectRelations([(:\"devops@devops.service\" {__entity_id__: '10000000000000000000000000000101'})]) | project src,relation,dest | limit 20"
```

`.topo` 支持 graph-call 风格的拓扑操作。`memory`、`file.memory`、`neo4j`、`gremlin` 和可选的 `local.ladybug` provider 都通过共享的 Go engine 支持受控只读 Cypher 兼容查询。`local.ladybug` 在使用 `-tags ladybug` 和本地 Ladybug runtime 构建时，仍然把图数据持久化到 Ladybug。`neo4j` 和 `gremlin` 将图数据持久化到各自后端，不会把用户 Cypher 直接转发给数据库。`gremlin` provider 不开放用户任意 Gremlin 脚本。

Cypher 可以在一次查询里返回完整实体属性和关系属性：

```bash
go run ./cmd/umctl --addr http://localhost:8080 query run demo ".topo | graph-call cypher(`MATCH (src)-[r]->(dest) RETURN src, r AS relation, dest LIMIT 20`)"
```

调用方如果希望显式表达属性 map 返回形态，可以使用 `properties(src)`、`properties(r)` 和 `properties(dest)`。

## 常用管道操作

- `with(...)`：source-specific 过滤。
- `project`：选择字段。
- `sort`：排序。
- `limit`：限制输出。
- `entity-call`：EntitySet 方法调用规划。
- `graph-call`：拓扑函数。

查看内置示例：

```bash
go run ./cmd/umctl --addr http://localhost:8080 query examples
```

## Explain

```bash
go run ./cmd/umctl --addr http://localhost:8080 query explain demo ".entity with(domain='devops', name='devops.service') | limit 5"
```

Explain 输出包含 source、provider、storage provider、filters 和 limits。

## 边界规则

- 不新增 Query Service 之外的公共 entity/relation/topology 读取 endpoint。
- CLI 领域读取保持在 `query run` 和 `query explain` 后面。
- AgentGateway resources 保持 metadata-only，运行时 rows 通过 tools 返回。
