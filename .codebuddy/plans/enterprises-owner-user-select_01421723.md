---
name: enterprises-owner-user-select
overview: 把「创建企业」表单里的主账号用户 ID 文本输入改为可搜索的用户选择器，禁止手输 ID；已绑定其他企业的用户标注并禁用；编辑时主账号只读展示；企业列表/详情展示主账号用户名+ID（后端补 owner 信息）。
todos:
  - id: backend-candidates
    content: 实现候选用户模型查询与 GET /api/enterprises/owner-candidates，并登记路由和访问令牌规则
    status: completed
  - id: backend-owner-dto
    content: 列表/详情 DTO 补齐 owner 字段，列表用批量用户查询避免 N+1
    status: completed
    dependencies:
      - backend-candidates
  - id: frontend-owner-select
    content: 扩展企业 types/api，新增可搜索的 enterprise-owner-select 组件（已绑定用户禁用）
    status: completed
    dependencies:
      - backend-owner-dto
  - id: frontend-form-list
    content: 表单接入选择器与编辑只读，列表/详情展示主账号名称加 ID
    status: completed
    dependencies:
      - frontend-owner-select
  - id: i18n-tests
    content: 同步七个语言 key，补前后端测试并执行 SQLite/MySQL 与构建校验
    status: completed
    dependencies:
      - frontend-form-list
---

## 产品概述

企业（/enterprises）创建流程中，企业必须绑定一个已有用户作为主账号。当前表单要求管理员手工输入「Owner user ID」数字，容易输错且无法确认对方是谁。目标是把该字段改为可搜索的用户选择器，并在列表/详情中直观展示主账号身份。

## 核心功能

- 创建企业时必须从用户列表中选择主账号，不再允许手工输入用户 ID。
- 用户选择器支持按用户名、显示名、邮箱或数字 ID 搜索，选项展示「显示名/用户名 + #ID + 邮箱」。
- 已绑定其他企业的用户在候选中标注「已绑定企业 X」并禁止选中；未选择主账号时无法提交。
- 编辑企业时主账号只读展示（含用户名与 ID），并提示创建后不可变更。
- 企业列表「Owner」列与详情页头部展示主账号的名称与 ID，名称缺失时回退显示 #用户 ID。
- 后端继续以所选用户为唯一归属依据，创建时仍校验用户存在、未绑定其他企业、企业编码唯一。

## 技术栈

- 后端：Go 1.26 + Gin + GORM（现有多数据库兼容要求：SQLite/MySQL/PostgreSQL）
- 前端：React 19 + TypeScript + TanStack Query + Base UI（`@/components/ui/combobox`）+ Tailwind CSS 4
- 国际化：`web/src/i18n/locales/{en,zh,zh-TW,fr,ja,ru,vi}.json`，用 `bun run i18n:sync` 同步

## 实现方案

### 总体策略

1. **候选用户接口**：新增 `GET /api/enterprises/owner-candidates?keyword=&limit=`（AdminAuth，`billing:read`），在一条 SQL 内 LEFT JOIN enterprises，返回用户公开字段与绑定企业信息；前端无需知道「谁已被绑定」的推导逻辑，禁用规则由服务端数据驱动。
2. **owner 信息补齐**：列表接口用一次 `WHERE id IN (...)` 批量查用户（避免 N+1），详情接口单查；DTO 增加 `owner` 字段，前端据此展示名称。
3. **选择器组件**：基于 Combobox 原语实现受控异步搜索组件（300ms 防抖 + `enabled: open`），服务端过滤，选中后回填摘要卡片。
4. **编辑只读**：编辑态渲染只读 owner 行，PUT 不携带 `user_id`（后端 `UpdateEnterprise` 本就不含该字段），保持「创建后不可变更」语义。

### 关键决策与权衡

- 不复用 `/api/user/search` 做选择器数据源：该接口不返回企业绑定状态，无法满足「已绑定用户禁用」，且改动它会影响用户管理页。新增专用接口，爆炸半径最小。
- 候选查询显式 `LEFT JOIN enterprises ON enterprises.user_id = users.id` 并过滤 `users.deleted_at IS NULL`；数字关键字追加 `users.id = ?`，其余走 `username/display_name/email LIKE`，与 `model.SearchUsers` 行为保持一致。
- 只返回 `id/username/display_name/email/status/enterprise_id/enterprise_name`，不返回 password/access_token 等敏感字段。
- owner 仅作展示增强，绝不参与权限判定；企业归属、授信、日志仍以 `enterprises.user_id` 为准。
- 性能：列表页 owner 查询为单次 IN 查询 O(n)；候选接口固定 `ORDER BY users.id DESC LIMIT ?`，limit 夹在 1–50（默认 20）；前端防抖 + TanStack Query 缓存（staleTime 30s）避免每次输入都打接口。

### 可靠性/边界

- 软删除用户不会出现在候选中；历史企业若主账号已被软删除，`owner` 返回空，前端回退 `#user_id` 不崩溃。
- 候选接口对空关键字返回最近用户，便于首次展开即可选择。
- 仍保留 `service.CreateEnterprise` 的存在性/唯一绑定校验作为最终防线（前端禁用不能替代服务端校验）。
- 新增管理端路由必须同步登记到 `middleware/access_token_routes.go`，否则路由完整性测试失败。

## 架构设计

```mermaid
flowchart LR
  A[EnterpriseFormSheet] --> B[EnterpriseOwnerSelect]
  B -->|debounced keyword| C[GET /api/enterprises/owner-candidates]
  C --> D[model.SearchEnterpriseOwnerCandidates]
  D --> E[(users LEFT JOIN enterprises)]
  A -->|create: user_id| F[POST /api/enterprises]
  F --> G[service.CreateEnterprise 校验]
  H[GET /api/enterprises] --> I[controller 批量查 owner]
  J[GET /api/enterprises/:id] --> K[controller 单查 owner]
```

## 目录结构（仅列出新增/修改文件）

```
new-api-enterprise/
├── model/
│   ├── enterprise.go                         # [MODIFY] 新增 EnterpriseOwnerCandidate 类型与 SearchEnterpriseOwnerCandidates（LEFT JOIN enterprises、软删除过滤、keyword/limit 处理）
│   ├── user.go                               # [MODIFY] 新增 GetUsersByIds(ids []int) (map[int]*User, error)，Omit password/access_token，供列表批量补 owner
│   └── enterprise_owner_candidates_test.go   # [NEW] SQLite 测试：按用户名/显示名/邮箱/数字 ID 搜索、软删除排除、已绑定企业标注、limit 夹取
├── controller/
│   └── enterprise.go                         # [MODIFY] 新增 GetEnterpriseOwnerCandidates；enterpriseListDTO 增加 owner（入参改为 owner map）；GetEnterprises 批量取 owner；GetEnterprise 单查 owner
├── router/
│   └── api-router.go                         # [MODIFY] enterpriseRoute 内新增 GET /owner-candidates（放在 /:id 之前，与 /api/user/search 先例一致）
├── middleware/
│   └── access_token_routes.go                # [MODIFY] 声明 "GET /api/enterprises/owner-candidates": billing:read
└── web/src/
    ├── features/enterprises/
    │   ├── types.ts                          # [MODIFY] 新增 EnterpriseOwner、EnterpriseOwnerCandidate、候选响应类型；EnterpriseListItem/EnterpriseDetail 增加 owner?: EnterpriseOwner | null
    │   ├── api.ts                            # [MODIFY] 新增 getEnterpriseOwnerCandidates({keyword, limit})
    │   ├── components/enterprise-owner-select.tsx        # [NEW] 受控异步搜索选择器：Combobox 原语 + 防抖 + 已绑定禁用 + 选中摘要，受控 value/onChange/disabled
    │   ├── components/enterprise-form-sheet.tsx          # [MODIFY] userId 输入框替换为选择器；创建态必选校验与 payload.user_id；编辑态只读 owner + 不可变更提示
    │   ├── components/enterprise-table.tsx               # [MODIFY] Owner 单元格改为「显示名/用户名 + #ID」，owner 缺失回退
    │   ├── components/enterprise-detail.tsx              # [MODIFY] 头部 Owner 文案改为名称 + #ID
    │   └── components/__tests__/enterprise-owner-select.test.tsx  # [NEW] mock 候选接口：已绑定项禁用、选中回调、空结果文案
    └── i18n/locales/*.json                   # [MODIFY] 七个语言文件补齐新文案 key
```

## 关键代码结构

```ts
// web/src/features/enterprises/types.ts
export interface EnterpriseOwner {
  id: number
  username: string
  display_name: string
  email?: string
}

export interface EnterpriseOwnerCandidate extends EnterpriseOwner {
  status: number
  enterprise_id: number   // >0 表示已绑定其他企业
  enterprise_name: string
}
```

```
// model/enterprise.go
type EnterpriseOwnerCandidate struct {
	Id             int    `json:"id"`
	Username       string `json:"username"`
	DisplayName    string `json:"display_name"`
	Email          string `json:"email"`
	Status         int    `json:"status"`
	EnterpriseId   int    `json:"enterprise_id"`
	EnterpriseName string `json:"enterprise_name"`
}

func SearchEnterpriseOwnerCandidates(keyword string, limit int) ([]EnterpriseOwnerCandidate, error)
```

## 执行注意事项

- 候选接口与 DTO 统一用 `common.ApiSuccess` / `common.ApiErrorT`；新增 API 文案为英文源串。
- `enterpriseListDTO` 只被 `GetEnterprises` 调用，改签名时同步唯一调用点；owner 为空必须显式返回 `null` 而非省略，避免前端类型分支歧义。
- 表单项宽度：选择器放在「Basic information」区并 `sm:col-span-2`，名称/编码保持两列布局。
- 选择器展开时不要触发 Dialog/Sheet 自动聚焦导致的意外展开，沿用 `enterprise` 现有 Sheet 结构与 `openOnFocus={false}` 默认行为。
- 新 key 使用 `bun run i18n:sync` 生成，禁止手工重排 JSON；已有的 `Owner user ID` 等旧 key 若同步后不再被引用由脚本清理，不要用 git checkout 整体回滚 locale 目录。
- 数据库验证口径：本机跑 SQLite + MySQL（`TEST_MYSQL_DSN` 未设置则 skip），PostgreSQL 本机不可用需在交付中明确说明未验证。