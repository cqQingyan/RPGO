# RP Backend (Go)

这是一个面向房间制 RP 的 Go 后端骨架，目标是为课设逐步扩展出完整功能。

## 当前能力

### 后端

- 健康检查与统计接口
- 用户注册、登录、注销、whoami
- 用户更新显示名、修改密码、删除账号
- 房间 CRUD（创建、读取、更新、删除）
- 用户维度房间隔离（`/api/user/rooms` 只返回所属房间）
- 房间状态管理（active / paused / archived）
- 房间克隆与导入/导出（含消息 + RAG 文档）
- 房间角色管理（添加、编辑、删除）
- 每角色独立 LLM 配置（模型、API Key、系统提示）
- 消息流转（分页、清空）
- 消息编辑与删除（按消息作者权限控制）
- 流式 LLM 回复（SSE）
- RAG 文档存取与关键词检索
- RAG 语义检索（分块 + 向量相似度，返回命中片段与分数）
- 社会模拟 tick（和谐度、紧张度、主题漂移）
- 蜂群协作 step（多角色多轮自动生成）
- 房间实时度量（`/api/user/rooms/{id}/metrics`）
- 房间事件实时推送（SSE + WebSocket）
- OpenAI 兼容的 `v1/models` 与 `v1/chat/completions`
- Mock LLM 提供者（无需外部 LLM 即可运行）
- 默认内存仓储，可切换到 MongoDB
- MongoDB 仓储适配层（含索引自动创建与高效分页查询）
- MongoDB 认证持久化（账号 + 会话）
- IP 速率限制中间件
- Webhook 事件分发（消息创建、蜂群步骤、状态变更）
- 管理端 API Key 保护
- 管理员用户 CRUD（创建用户、修改角色、重置密码、删除账号）
- 示例房间一键种子初始化
- CORS 跨域支持（含自定义头 X-Session-Token / X-API-Key）
- 可直接在 Windows Server 2019/2022 上运行

### 前端（Vue 3 + TypeScript + Vite）

- 认证首页：登录、注册、身份查看、显示名修改、密码修改、账号删除
- 用户中心：房间列表（搜索、标签筛选）、创建、克隆、模拟、删除
- 用户中心：账号设置面板
- 房间详情：房间信息与世界设定在线编辑
- 房间详情：角色管理（添加、编辑、删除、LLM 配置）
- 房间详情：消息流（分页加载、关键词搜索、流式 AI 回复、蜂群执行）
- 房间详情：消息编辑/删除（本人或管理员）
- 房间详情：RAG 知识库管理
- 房间详情：RAG 语义搜索结果展示（相似度、分块命中片段）
- 管理中心：用户列表、创建用户、角色切换、密码重置、删除账号
- 管理中心：全局房间列表、删除、导入 JSON
- 统一 ConfirmModal 替代浏览器原生 confirm
- Toast 通知系统
- 暗色主题，响应式布局

## 设计目标

- 后端：Go
- Web 前端：Vue 或其他 TypeScript 技术栈
- 桌面端：Go + WebView2
- 安卓端：原生 Kotlin
- 数据库：MongoDB（服务器端）、SQLite（客户端）
- 支持接入 `vlakun` 的 OpenAI 兼容接口

## 运行方式

### 1. 设置环境变量

```powershell
$env:HTTP_ADDR=':8088'
$env:LLM_PROVIDER='mock'
$env:AUTH_SECRET='rpbackend-dev-secret'
$env:CORS_ALLOW_ALL='true'
```

可选 MongoDB：

```powershell
$env:MONGO_URI='mongodb://localhost:27017'
$env:MONGO_DB='rpbackend'
```

可选 OpenAI 兼容模型服务：

```powershell
$env:LLM_PROVIDER='openai-compatible'
$env:LLM_BASE_URL='http://127.0.0.1:1234'
$env:LLM_API_KEY=''
$env:LLM_MODEL='gpt-4o-mini'
```

### 2. 启动

```powershell
go run ./cmd/rpbackend
```

如果设置了 `MONGO_URI`，后端会优先使用 MongoDB；连接失败时会自动回退到内存仓储。
Mongo 启动时会自动创建房间、消息、文档相关索引，以保证常见查询和唯一约束正常工作。
当 `MONGO_URI` 可用时，用户账号与 session 也会写入 MongoDB，因此重启后可以继续登录同一批账号。

## API 概览

### 公共

- `GET /api/health`
- `GET /api/stats`
- `GET /api/models`

### 认证

- `POST /api/auth/register`
- `POST /api/auth/login`
- `GET /api/auth/whoami`
- `GET /api/auth/me` / `PATCH /api/auth/me` / `DELETE /api/auth/me`
- `POST /api/auth/password`
- `POST /api/auth/logout`

### 用户维度（需 Session Token）

- `GET /api/user/rooms` · `POST /api/user/rooms`
- `GET /api/user/rooms/{id}` · `PUT /api/user/rooms/{id}` · `DELETE /api/user/rooms/{id}`
- `PATCH /api/user/rooms/{id}/status`
- `GET /api/user/rooms/{id}/metrics`
- `GET /api/user/rooms/{id}/export`
- `POST /api/user/rooms/{id}/clone`
- `POST /api/user/rooms/{id}/characters` · `PATCH /api/user/rooms/{id}/characters/{cid}` · `DELETE /api/user/rooms/{id}/characters/{cid}`
- `GET /api/user/rooms/{id}/messages?limit=&offset=` · `POST /api/user/rooms/{id}/messages` · `DELETE /api/user/rooms/{id}/messages`
- `POST /api/user/rooms/{id}/stream`
- `GET /api/user/rooms/{id}/rag` · `POST /api/user/rooms/{id}/rag` · `DELETE /api/user/rooms/{id}/rag/{docId}`
- `POST /api/user/rooms/{id}/simulate`
- `POST /api/user/rooms/{id}/swarm?turns=N`

### 管理员（需 X-API-Key）

- `GET /api/admin/users` · `POST /api/admin/users`
- `PATCH /api/admin/users/{id}` · `DELETE /api/admin/users/{id}`
- `POST /api/admin/users/{id}/password`
- `GET /api/admin/rooms` · `DELETE /api/admin/rooms/{id}`
- `POST /api/admin/rooms/import`
- `POST /api/admin/demo/seed`

### 旧版公共（兼容）

- `GET /api/rooms` · `POST /api/rooms` · `GET /api/rooms/{id}` · `PUT /api/rooms/{id}` · `DELETE /api/rooms/{id}`
- 角色 / 消息 / RAG / 模拟 / 蜂群 / 克隆同上

### OpenAI 兼容

- `GET /v1/models`
- `POST /v1/chat/completions`

## 内置页面

- `/` — 认证首页（登录 / 注册 / 账号操作）
- `/user` — 用户中心（房间列表、创建、账号设置）
- `/room/:id` — 房间详情（角色、消息、RAG、模拟）
- `/admin` — 管理中心（用户管理、房间管理、导入）

## Vue 前端工程

前端正式工程位于 `frontend/` 目录，使用 Vue 3 + TypeScript + Vite。

```powershell
cd frontend
npm install
npm run dev
```

开发模式下会把 `/api` 和 `/v1` 代理到本地后端 `http://localhost:8088`。
如果后端启动目录下存在 `frontend/dist/index.html`，Go 服务会优先托管这个正式前端；否则继续使用内置最小 UI。

## 认证说明

- 普通用户接口通过 `X-Session-Token`、`X-API-Token` 或 `Authorization: Bearer <token>` 传递会话令牌。
- 管理员接口默认使用 `ADMIN_API_KEY` 保护；如果未设置该值，则开发模式下不额外限制。
- 注册接口默认创建普通用户；创建管理员账号需要管理员权限。
- 用户注册/登录产生的账号与会话在 Mongo 模式下会持久化保存。

## 下一步建议

- 为 RAG 引入向量化嵌入与分块策略
- 为社会模拟加入可配置规则与事件系统
- 为蜂群系统加入角色协作调度器
- 拆出桌面壳（Go + WebView2）
- 安卓端 Kotlin 客户端
- 消息编辑与撤回
- 房间协作（多用户共享同一房间）
- WebSocket 实时推送
