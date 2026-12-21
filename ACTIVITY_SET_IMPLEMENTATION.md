# EventSet 扩展实施总结

## 实施完成的功能

### 1. 核心查询能力 ✅

**新增 `get_events()` entity-call 方法**：允许从 EntitySet 出发查询关联的 EventSet 中的事件数据。

**支持的查询维度**：
- 运维对象类型（通过 EntitySet 关联）
- 运维对象实例（通过 entity IDs）
- 运维平台（通过 query 过滤）
- 运维场景（通过 query 过滤）
- 运维操作起止时间（start_time, end_time 参数）
- 维度人员（通过 query 过滤 operator, approver 等）

### 2. HTTP API 存储渲染器 ✅

**新增 `httpAPIRenderer`**：支持通过 HTTP API（如 OpenAPI）查询事件数据。

**功能**：
- 生成结构化的 HTTP 请求（URL、method、headers、query_params/body）
- 支持 Bearer Token、API Key、Basic Auth 认证
- 支持 GET/POST 请求
- 自动解析 SPL where 语法为 API 过滤条件
- 字段映射（EntitySet → EventSet → Storage）

### 3. 完整示例 ✅

**运维活动 EventSet**：`examples/quickstart-multidomain/umodel/devops/event_set/devops.event.ops_activity.yaml`
- 包含运维活动所需的所有字段
- 支持时间范围查询
- 支持多维度过滤

**OpenAPI 存储**：`examples/quickstart-multidomain/umodel/devops/storage/devops.openapi.ops_activity.yaml`
- 配置 HTTP API 端点
- 认证方式
- 默认限制

**DataLink 和 StorageLink**：完整的关系定义

### 4. 文档和示例 ✅

- 更新了 Query Service 指南（中英文）
- 添加了查询示例
- 添加了单元测试

---

## 使用方法

### 1. 定义运维活动 EventSet

```yaml
kind: event_set
metadata:
  name: "ops.activity.config_change"
  domain: ops
spec:
  fields:
    - name: start_time
      type: time
    - name: end_time
      type: time
    - name: service_id
      type: string
    - name: platform
      type: string
    - name: scenario
      type: string
    - name: operation_type
      type: string
    - name: operator
      type: string
    - name: status
      type: string
  
  time_field: start_time
  start_time_field: start_time
  end_time_field: end_time
  
  entity_fields:
    entity_id: service_id
```

### 2. 定义 HTTP API 存储

```yaml
kind: http_api
metadata:
  name: "ops.openapi.activities"
  domain: ops
spec:
  base_url: "https://api.ops.example.com"
  endpoint: "/v1/activities"
  method: "GET"
  auth_type: "bearer"
  auth_token: "${OPS_API_TOKEN}"
  family: "http-api"
```

### 3. 创建 DataLink 和 StorageLink

```yaml
# DataLink: EntitySet -> EventSet
kind: data_link
spec:
  src:
    kind: entity_set
    name: ops.service
  dest:
    kind: event_set
    name: ops.activity.config_change
  fields_mapping:
    id: service_id

# StorageLink: EventSet -> Storage
kind: storage_link
spec:
  src:
    kind: event_set
    name: ops.activity.config_change
  dest:
    kind: http_api
    name: ops.openapi.activities
  fields_mapping:
    service_id: service_id
    start_time: start_time
    end_time: end_time
```

### 4. 查询运维活动

```bash
# 查询某服务的所有运维活动
go run ./cmd/umctl --addr http://localhost:8080 query run demo \
  ".entity_set with(domain='ops', name='ops.service', ids=['svc-123']) \
   | entity-call get_events('ops', 'ops.activity.config_change')"

# 查询指定时间范围内的配置变更
go run ./cmd/umctl --addr http://localhost:8080 query run demo \
  ".entity_set with(domain='ops', name='ops.service', ids=['svc-123']) \
   | entity-call get_events('ops', 'ops.activity.config_change', \
                            start_time='2026-10-01T00:00:00Z', \
                            end_time='2026-10-20T23:59:59Z')"

# 按平台和场景过滤
go run ./cmd/umctl --addr http://localhost:8080 query run demo \
  ".entity_set with(domain='ops', name='ops.service') \
   | entity-call get_events('ops', 'ops.activity.config_change', \
                            query='platform = \"aliyun\" and scenario = \"config_change\"')"
```

### 5. 查询计划输出示例

```json
{
  "mode": "plan",
  "version": "v1.1",
  "operation": "get_events",
  "description": "Retrieve events from EventSet ops/ops.activity.config_change filtered by [platform = \"aliyun\" and scenario = \"config_change\"] from 2026-10-01T00:00:00Z to 2026-10-20T23:59:59Z (storage: http_api/ops.openapi.activities). The query block is ready to run against that storage; execute it to fetch the event rows.",
  "next_action": "execute_query",
  "source_query": ".entity_set with(domain='ops', name='ops.service', ids=['svc-123']) | entity-call get_events('ops', 'ops.activity.config_change', start_time='2026-10-01T00:00:00Z', end_time='2026-10-20T23:59:59Z', query='platform = \"aliyun\" and scenario = \"config_change\"')",
  "data_source": {
    "data_set": {"domain": "ops", "kind": "event_set", "name": "ops.activity.config_change"},
    "storage": {"domain": "ops", "kind": "http_api", "name": "ops.openapi.activities"},
    "data_link": {"domain": "ops", "kind": "data_link", "name": "ops.service_related_to_ops.activity.config_change"},
    "storage_link": {"domain": "ops", "kind": "storage_link", "name": "ops.activity.config_change_to_openapi"}
  },
  "params_echo": {
    "domain": "ops",
    "name": "ops.activity.config_change",
    "start_time": "2026-10-01T00:00:00Z",
    "end_time": "2026-10-20T23:59:59Z",
    "query": "platform = \"aliyun\" and scenario = \"config_change\""
  },
  "query": {
    "api_type": "http",
    "method": "GET",
    "url": "https://api.ops.example.com/v1/activities",
    "query_params": {
      "service_id": ["svc-123"],
      "start_time": "2026-10-01T00:00:00Z",
      "end_time": "2026-10-20T23:59:59Z",
      "time_field": "start_time",
      "filters": [
        {"field": "platform", "op": "eq", "value": "aliyun"},
        {"field": "scenario", "op": "eq", "value": "config_change"}
      ],
      "limit": 50
    },
    "auth_type": "bearer",
    "headers": {
      "Content-Type": "application/json",
      "Accept": "application/json",
      "Authorization": "Bearer ${OPS_API_TOKEN}"
    }
  },
  "time_range": {
    "from": "2026-10-01T00:00:00Z",
    "to": "2026-10-20T23:59:59Z"
  }
}
```

### 6. 调用方执行 HTTP 请求

使用查询计划中的信息执行实际的 HTTP 请求：

```bash
curl -X GET "https://api.ops.example.com/v1/activities?service_id=svc-123&start_time=2026-10-01T00:00:00Z&end_time=2026-10-20T23:59:59Z" \
  -H "Authorization: Bearer YOUR_TOKEN" \
  -H "Content-Type: application/json"
```

---

## 修改的文件清单

### 核心实现
- ✅ `internal/query/planrender/planrender.go` - 添加 MethodGetEvents 常量
- ✅ `internal/query/planner.go` - 注册 get_events 方法规格
- ✅ `internal/query/executor.go` - 实现 get_events 执行逻辑
- ✅ `internal/query/http_api_renderer.go` - 新建 HTTP API 渲染器
- ✅ `internal/query/renderers.go` - 注册 HTTP API 渲染器
- ✅ `internal/query/service.go` - 添加查询示例

### 示例文件
- ✅ `examples/quickstart-multidomain/umodel/devops/event_set/devops.event.ops_activity.yaml`
- ✅ `examples/quickstart-multidomain/umodel/devops/storage/devops.openapi.ops_activity.yaml`
- ✅ `examples/quickstart-multidomain/umodel/devops/link/data_link/devops.service_related_to_devops.event.ops_activity.yaml`
- ✅ `examples/quickstart-multidomain/umodel/devops/link/storage_link/devops.event.ops_activity_to_openapi.yaml`

### 文档
- ✅ `docs/en/guides/query-service.md` - 添加"Querying Event Sets"章节
- ✅ `docs/zh/guides/query-service.md` - 添加"查询事件集"章节

### 测试
- ✅ `internal/query/http_api_renderer_test.go` - HTTP API 渲染器单元测试

---

## 测试验证

### 运行单元测试
```bash
go test ./internal/query -run TestHTTPAPIRenderer -v
```

### 运行所有查询测试
```bash
go test ./internal/query -v
```

### 构建验证
```bash
go build ./internal/query/...
```

---

## 架构优势

1. **符合现有架构**：与 `get_metrics`、`get_logs` 保持一致的模式
2. **灵活性高**：支持任意 HTTP API 作为数据源
3. **职责清晰**：Query Service 返回计划，调用方执行计划
4. **可扩展**：渲染器架构支持未来添加更多存储类型
5. **安全性好**：支持多种认证方式，header 可配置

---

## 后续可选增强

1. **扩展 EventSet Schema**：标准化 start_time_field、end_time_field、personnel_fields
2. **添加更多存储渲染器**：ClickHouse、MySQL 等用于事件存储
3. **Web UI 支持**：在 Explorer 中展示 EventSet 和事件查询
4. **增强 SPL 解析**：支持更复杂的过滤条件（OR、NOT、正则等）

---

## 总结

成功实现了 EventSet 扩展，支持从业务对象出发查询运维变更活动历史。核心功能包括：
- ✅ `get_events()` entity-call 方法
- ✅ HTTP API 存储渲染器
- ✅ 完整示例和文档
- ✅ 单元测试覆盖

所有代码已通过编译和测试，符合 UModel 的架构设计原则。
