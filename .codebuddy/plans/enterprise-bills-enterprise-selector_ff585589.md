---
name: enterprise-bills-enterprise-selector
overview: 把企业账单页（/enterprise-bills）里手工填写「企业 ID」的输入框改为可搜索的企业选择器，并在账单列表/详情中显示企业名称而非纯 ID。
todos:
  - id: backend-enterprise-options
    content: 新增 /api/enterprises/options 接口、访问令牌 scope 与文档
    status: completed
  - id: backend-statement-enterprise-name
    content: 账单列表与详情批量回填企业名称并补 model 单测
    status: completed
  - id: frontend-enterprise-select
    content: 新增 EnterpriseSelect 组件、API 封装与交互测试
    status: completed
    dependencies:
      - backend-enterprise-options
  - id: frontend-bills-page
    content: 改造企业账单筛选、生成草稿弹窗、列表列与详情抽屉
    status: completed
    dependencies:
      - frontend-enterprise-select
      - backend-statement-enterprise-name
  - id: i18n-locales
    content: 补齐 7 个语言文件文案并清理废弃企业 ID key
    status: completed
    dependencies:
      - frontend-enterprise-select
      - frontend-bills-page
  - id: verify-tests
    content: 运行 go test、bun check、lint、vitest 并修复失败项
    status: completed
    dependencies:
      - backend-enterprise-options
      - backend-statement-enterprise-name
      - frontend-enterprise-select
      - frontend-bills-page
      - i18n-locales
  - id: review-frontend
    content: 用 [skill:frontend-code-review] 审查前端改动，按结论用 [skill:fix] 修复
    status: completed
    dependencies:
      - verify-tests
---

## 产品概述

企业账单管理页（/enterprise-bills）目前需要人工填写「企业 ID」并记住数字编号，既不直观也容易填错。本次改造把企业改为**可搜索、可选择**的形态，并让账单列表与详情直接展示企业名称，使运营人员在筛选、出账、核对时无需再接触原始 ID。

## 核心功能

- **列表筛选改造**：原来的「企业 ID 输入框 + Filter 按钮」替换为可搜索的企业选择器，支持按企业名称、编码或 ID 搜索；选择后立即以第 1 页刷新列表；提供「全部企业」选项用于清空筛选。
- **生成草稿弹窗改造**：原「企业 ID」数字输入框替换为同一企业选择器，必须选中企业才能提交；未选中时给出明确提示，不再做数字格式校验。
- **列表企业列**：不再显示 `#123`，改为显示企业名称，名称缺失时回退显示 ID；次要信息展示企业编码。
- **账单详情抽屉**：补充「企业」信息，显示企业名称而非仅有账单号。
- **选择器交互**：下拉面板支持输入即搜、加载中、无匹配、加载失败、键盘可操作与无障碍状态；打开页面不预加载，仅展开时才请求。
- **非目标**：顶部统计卡口径、URL 参数持久化、企业自助页（/enterprise）均不在本次范围内。

## 技术栈（沿用现有工程）

- 后端：Go 1.26、Gin、GORM v2，需同时兼容 SQLite、MySQL、PostgreSQL
- 前端：React 19、TypeScript、TanStack Query、Base UI（Popover、Command）、Tailwind CSS 4、Bun
- i18n：i18next，`web/src/i18n/locales/{en,zh,zh-TW,fr,ru,ja,vi}.json`，key 即英文源文案

## 实现思路

1. **新增轻量选择器接口**：`GET /api/enterprises/options?keyword=&limit=`，返回 `{ items: [{ id, name, code, status, billing_mode }] }`。keyword 模糊匹配 name、code，当 keyword 可解析为正整数时追加主键等值匹配；limit 默认 20、上限 100，按 id 倒序。不复用 `/api/enterprises`，因为该接口每次调用都会附带全表聚合统计与 owner 联查，作为输入态搜索接口过重。
2. **账单展示企业名称**：在 `model.BillingStatement` 增加不落库展示字段 `EnterpriseName`、`EnterpriseCode`（`gorm:"-"` + `json:",omitempty"`），由 `model.AttachBillingStatementEnterprises` 对本次结果集做一次 `IN` 批量回填；仅在 `ListEnterpriseBills` 与 `GetEnterpriseStatementDetail` 出口调用，不在 `GetBillingStatementById` 内部触发，避免出账、收款、作废等事务路径多一次查询。
3. **前端选择器组件**：新增 `EnterpriseSelect`，以 `EnterpriseOwnerSelect` 为范式（Popover + Command + `useDebounce` 300ms + `requireServerSuccess`），`enabled: open` 控请求、`staleTime` 30s、`placeholderData` 保持旧结果避免闪烁；`allowClear` 时在列表顶部提供「全部企业」项并回调 null。
4. **页面接入**：筛选区用 `EnterpriseOption | null` 取代 `enterpriseInput` 字符串；生成草稿弹窗同样持有 `EnterpriseOption | null`，提交前判空提示；列表企业列渲染名称与编码，缺失回退 `#id`；详情抽屉新增企业摘要项。
5. **i18n**：新增 `Select enterprise`、`Search enterprises by name, code or ID`、`No matching enterprises`、`All enterprises`、`Select an enterprise first`；删除已无引用的 `Enterprise ID`、`Enterprise ID is required`。全部 7 个 locale 手工同位置插入，**不执行** `bun run i18n:sync`（工作区 locale 文件存在用户未提交修改，sync 会整体重排重写）。

## 关键取舍

- **服务端搜索 vs 全量加载**：企业数量不可控，服务端搜索避免首次拉全量与 200 条截断问题。
- **独立 options 接口 vs 复用企业列表**：遵循 `owner-candidates` 既有先例，隔离重查询，稳定选择器契约。
- **batch 回填 vs JOIN**：JOIN 会改动共享的 `ListBillingStatements`（自助端也在用），batch helper 改动面更小且同样只有一次查询。

## 性能与可靠性

- options 查询：单表条件查询 + LIMIT，无关联；复杂度 O(logN + limit)，关键词纯数字时走主键匹配。
- 账单列表：原有 count + 分页两次查询之外仅增加 1 次企业名称批量查询，按页内去重后的企业集合查询，杜绝 N+1。
- 前端：300ms 防抖；未展开不请求；同一关键词命中缓存；空态、失败态、加载态均不阻塞页面其他操作。
- 数据缺失：企业被删除或名称为空时，前端回退 `#id`，不出现空白列。

## 实现注意事项

- 新增路由必须同步 `middleware/access_token_routes.go`，声明 `GET /api/enterprises/options` 为 `accessTokenScopeRule("billing:read")`，否则 `TestAccessTokenRouteRulesCoverEveryDashboardRoute` 会因「面板路由未声明」失败；静态路由需注册在 `/:id` 之前（与既有 `/owner-candidates` 一致）。
- 生成草稿弹窗是 modal Dialog，选择器的浮层需复用 `enterprise-owner-select.tsx` 中的 `onPointerDown`、`onWheel`、`onTouchMove` 阻断写法，确保焦点与点击不被弹窗焦点陷阱吞掉；必须补一条「弹窗内选中企业」的交互测试。
- 新组件 props 不解构，直接 `props.xxx` 访问，遵循前端规范；无必要不新增通用抽象。
- 后端新增查询为只读、无 schema 变更；仍要在 SQLite 跑通新单测，并说明未触及方言差异。
- 不修改 `/api/enterprises` 返回结构，不改 `BillingStatementFilter` 现有 keyword 语义。

## 目录结构

```
new-api-enterprise/
├── model/
│   ├── enterprise.go                    # [MODIFY] 新增 EnterpriseOption 结构与 SearchEnterpriseOptions：keyword 匹配 name/code，数字关键词匹配 id，limit 归一化（默认 20、上限 100），按 id 倒序。
│   ├── billing_statement.go             # [MODIFY] BillingStatement 增加 EnterpriseName/EnterpriseCode 展示字段（gorm:"-"，omitempty）；新增 AttachBillingStatementEnterprises 批量回填（去重 id 一次 IN 查询）。
│   └── enterprise_options_test.go       # [NEW] SQLite 用例：按 name/code 搜索、按数字 id 搜索、limit 截断、空关键词返回最近企业、名称回填与缺失回退。
├── controller/
│   ├── enterprise.go                    # [MODIFY] 新增 GetEnterpriseOptions，limit 解析与响应 { items }，不引入额外聚合。
│   └── enterprise_bill.go               # [MODIFY] ListEnterpriseBills 在 SetItems 前调用名称回填；错误沿用 common.ApiErrorT。
├── service/
│   └── enterprise_statement.go          # [MODIFY] GetEnterpriseStatementDetail 返回前回填单条账单的企业名称，供详情抽屉与出账响应复用。
├── router/
│   └── api-router.go                    # [MODIFY] 在 /api/enterprises 组内、/:id 之前注册 GET /options。
├── middleware/
│   └── access_token_routes.go           # [MODIFY] 增加 GET /api/enterprises/options 的 billing:read scope 规则。
├── docs/
│   └── enterprise-postpaid-billing.md   # [MODIFY] §5 API 清单补充 options 接口说明。
└── web/src/
    ├── features/enterprises/
    │   ├── types.ts                     # [MODIFY] 新增 EnterpriseOption 类型（id、name、code、status、billing_mode）。
    │   ├── api.ts                       # [MODIFY] 新增 getEnterpriseOptions({ keyword, limit })，返回 items。
    │   └── components/
    │       ├── enterprise-select.tsx    # [NEW] 可搜索企业选择器：Popover + Command，防抖服务端搜索，加载/空/失败态，allowClear 的「全部企业」项，role=combobox 与 aria-expanded，宽度自适应。
    │       └── __tests__/enterprise-select.test.tsx # [NEW] 覆盖已选值无需请求、展开加载并选中回调、清空为 null、无匹配空态、弹窗场景下可选中。
    ├── features/enterprise-bills/
    │   ├── types.ts                     # [MODIFY] BillingStatement 增加可选 enterprise_name、enterprise_code。
    │   ├── index.tsx                    # [MODIFY] 筛选改用 EnterpriseSelect（选择即查询并回到第 1 页）；生成草稿弹窗改用选择器并做必选校验；企业列展示名称与编码，缺失回退 ID；移除 enterpriseInput、Filter 按钮与 Search 图标。
    │   └── components/bill-detail-sheet.tsx # [MODIFY] 摘要区新增「企业」，展示 statement.enterprise_name，缺失回退 #id。
    └── i18n/locales/*.json              # [MODIFY] 7 个语言文件新增 5 个选择器文案 key，删除 2 个不再使用的企业 ID key。
```

## 关键代码结构

```ts
export interface EnterpriseOption {
  id: number
  name: string
  code: string
  status: number
  billing_mode: EnterpriseBillingMode
}
```

```ts
interface EnterpriseSelectProps {
  value: EnterpriseOption | null
  onValueChange: (option: EnterpriseOption | null) => void
  placeholder?: string
  disabled?: boolean
  allowClear?: boolean
  invalid?: boolean
  className?: string
}
```

```
func SearchEnterpriseOptions(keyword string, limit int) ([]EnterpriseOption, error)
func AttachBillingStatementEnterprises(statements []*BillingStatement) error
```

## Agent Extensions

### Skill

- **frontend-code-review**
- Purpose: 按仓库前端检查清单评审新增选择器组件、账单页改造与详情抽屉的改动（组件复用、无障碍、i18n、测试覆盖、性能）。
- Expected outcome: 输出可执行的评审结论，指出必须修复的问题并确认复用与规范符合性。
- **fix**
- Purpose: 对本次改动文件执行 lint 与格式化修复，确保 oxlint、oxfmt 检查通过。
- Expected outcome: 改动文件无 lint error、格式检查通过。