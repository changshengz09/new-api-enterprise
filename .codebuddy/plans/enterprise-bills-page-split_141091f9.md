---
name: enterprise-bills-page-split
overview: 把 /enterprise 页面的「账单」Tab 拆成独立的个人「企业账单」页面 /enterprise/bills（表格 + 分页 + 只读详情抽屉），并在侧边栏新增「企业账单」菜单；「企业授信」与「企业账单」两个个人菜单对所有管理员隐藏，管理员菜单组的 /enterprise-bills 保持不变。
todos:
  - id: sidebar-admin-hidden
    content: 扩展侧边栏角色过滤并新增企业账单菜单，企业授信与企业账单对管理员隐藏
    status: completed
  - id: split-credit-page
    content: 重构 /enterprise 授信页，移除账单页签、账单查询、卡片列表与详情弹窗
    status: completed
  - id: extract-bill-detail-view
    content: 抽取只读账单展示组件，管理员抽屉改为复用且保持全部操作不变
    status: completed
  - id: self-bills-page
    content: 新增 /enterprise/bills 路由及企业账单表格、分页、只读详情抽屉与空态
    status: completed
    dependencies:
      - split-credit-page
      - extract-bill-detail-view
  - id: update-tests
    content: 更新授信页用例，新增账单页分页与抽屉用例、菜单角色可见性用例
    status: completed
    dependencies:
      - sidebar-admin-hidden
      - split-credit-page
      - self-bills-page
  - id: verify-frontend
    content: 生成路由树后运行类型检查、lint 与受影响测试，并用 [skill:frontend-code-review] 复核
    status: completed
    dependencies:
      - update-tests
---

## 产品概述

把企业后付用户「企业授信」页面里的账单页签拆分为独立的「企业账单」页面，并调整侧边栏个人菜单的角色可见性；管理员侧原有的企业账单能力保持完全不变。

## 核心功能

- 「企业授信」页（/enterprise）只保留信用额度环形概览、额度预警、日用量趋势与按模型用量，不再包含账单页签。
- 新增独立「企业账单」页（/enterprise/bills）：以表格展示账单号、账期、状态、总金额、已付金额、到期时间；支持上一页/下一页分页；点击查看详情打开右侧只读抽屉，展示账单指标、按模型明细与回款记录。
- 个人菜单新增「企业账单」，与「企业授信」并列；这两个菜单对所有管理员隐藏，命令面板同步隐藏。管理员手动输入 URL 仍可打开页面（未绑定企业时展示空态）。
- 未绑定企业的用户在企业账单页看到与授信页一致的「无企业授信账户」空态；无账单时展示「暂无账单」空态。
- 管理员菜单组原有的「企业账单」（/enterprise-bills）入口、管理端表格、统计、筛选、开票/作废/回款/导出等能力保持不变。

## 技术栈

- 前端：React 19 + TypeScript + TanStack Router（文件路由）+ TanStack Query + Tailwind CSS 4 + 现有 UI 组件（Table/Sheet/Tooltip/Button/Card）
- 测试：Vitest + React Testing Library
- 后端：无需改动。`/api/enterprise` 自助接口已具备 `/self`、`/usage`、`/bills`、`/bills/:id`，且服务端已强制企业归属校验

## 实现方案

### 1. 菜单角色可见性

- `web/src/components/layout/types.ts` 的 `BaseNavItem` 新增 `hiddenForAdmin?: boolean`，语义是「仅菜单隐藏，不拦截路由」。
- `web/src/hooks/use-sidebar-view.ts` 的 root 菜单过滤中，在现有 `requiredRole` 判断前增加：`isAdmin` 且 `item.hiddenForAdmin` 时排除该项。该 hook 同时被侧边栏与命令面板消费，一处过滤即可覆盖。
- `web/src/hooks/use-sidebar-data.ts`：
- 「Enterprise credit」增加 `hiddenForAdmin: true`。
- 其后新增「Enterprise bills」→ `/enterprise/bills`，图标 `ReceiptText`，同样 `hiddenForAdmin: true`。
- 管理员组的「Enterprise bills」→ `/enterprise-bills` 完全不动。
- 不新增路由守卫（用户已确认仅隐藏菜单）；`/enterprise` 与 `/enterprise/bills` 保持无角色拦截。

### 2. 页面拆分

- 新增 `web/src/routes/_authenticated/enterprise/bills.tsx`，`createFileRoute('/_authenticated/enterprise/bills')`，渲染 `EnterpriseSelfBills`，无 `beforeLoad`。
- `web/src/features/enterprise/index.tsx` 移除 `Tabs`、账单查询、账单卡片列表、`SelfBillDialog` 及不再使用的 import；保留信用概览卡片、预警块、日用量图表与按模型用量表格，直接纵向排列。
- 新增 `web/src/features/enterprise/bills.tsx`：
- 先用 `getEnterpriseSelf()`（queryKey `['enterprise-self']`）判断是否绑定企业，未绑定渲染共享空态；`enabled` 依赖 summary 成功后，再请求 `getEnterpriseSelfBills({ p: page, page_size: 20 })`。
- 分页 queryKey 为 `['enterprise-self-bills', page, pageSize]`，并用 `placeholderData: (prev) => prev` 避免翻页闪烁。
- 表格列与管理员页保持一致（去掉企业列）：账单号、账期、状态、总金额、已付金额、到期时间、操作；沿用 `billStatusMeta` / `formatCents` / `formatPeriod` / `formatDateTime`。
- 分页区沿用管理员页的「总数文案 + 上一页 / 当前页 / 下一页」形态，`totalPages = max(1, ceil(total / pageSize))`。
- 订阅 `useSystemConfigStore((state) => state.config.currency)`，保证「货币与展示」切换后金额即时刷新。

### 3. 详情抽屉复用（只读）

- 新增 `web/src/features/enterprise-bills/components/bill-detail-view.tsx`，把管理员抽屉中的只读展示整体抽出：指标网格、作废原因提示、按模型明细表、回款时间线；保留原有 class 与排列顺序，做到视觉零变化。
- `bill-detail-sheet.tsx` 改为渲染该展示组件，导出 xlsx、开票、删除草稿、登记回款、作废等操作区与加载逻辑留在原组件，行为不变。
- 新增 `web/src/features/enterprise/components/self-bill-detail-sheet.tsx`：使用 `Sheet` 右侧抽屉，调用 `getEnterpriseSelfBill(id)`（queryKey `['enterprise-self-bill', billId]`），复用展示组件，不提供任何写操作。
- 不得从自助页面调用 `/api/enterprise-bills/*`（该组接口挂 `AdminAuth`）；自助端也没有 xlsx 导出接口，因此抽屉不放导出按钮。

### 4. 共享空态

- 新增 `web/src/features/enterprise/components/no-enterprise-card.tsx`，承载「No enterprise credit account」卡片，供授信页与账单页复用，避免重复实现。

### 数据流与性能

- 授信页与账单页共用 `['enterprise-self']` 缓存，页面间切换不会重复请求企业概要。
- 账单列表按页缓存，每页 20 条，表格规模小，无需虚拟滚动；详情按账单 id 缓存，关闭抽屉后再次打开命中缓存。
- 查询保持 `retry: false`，与现有授信页一致。

## 实施注意

- `web/src/routeTree.gen.ts` 由 rsbuild 的 TanStack Router 插件生成，仓库无 `tsr` CLI；新增路由文件后必须执行一次 `bun run build`（或短暂启动 `bun run dev`）完成生成，禁止手工编辑该文件。
- `features/enterprise/index.tsx` 删除账单逻辑时同步清理未使用的 import，避免 lint 报错；`SectionPageLayout.Title` 仍为「Enterprise credit」。
- 测试中的角色判定以 `ROLE.ADMIN`（10）为界，`SUPER_ADMIN`（100）同样不可见。
- i18n 复用已有 key（Enterprise bills / Enterprise credit / Billing period / Total amount / Paid amount / Due at / View details / Previous / Next / No statements yet / Loading...），无需改 7 个 locale 文件；若新增文案必须同步全部语言。
- 非成员直连 `/enterprise/bills` 时，`getEnterpriseSelf` 会返回业务失败；页面按 `!summary` 展示空态，与现有授信页行为保持一致，不额外扩大改动范围。

## 目录结构

```text
web/src/
├── components/layout/
│   └── types.ts                                      # [MODIFY] BaseNavItem 增加 hiddenForAdmin，注释说明仅影响菜单不影响路由
├── hooks/
│   ├── use-sidebar-view.ts                           # [MODIFY] root 菜单过滤：管理员排除 hiddenForAdmin 项
│   ├── use-sidebar-data.ts                           # [MODIFY] 企业授信加 hiddenForAdmin；新增企业账单项 /enterprise/bills
│   └── __tests__/sidebar-config.test.tsx             # [MODIFY] 新增普通用户可见、管理员不可见的角色用例
├── routes/_authenticated/enterprise/
│   └── bills.tsx                                     # [NEW] 注册 /enterprise/bills，无角色守卫，渲染 EnterpriseSelfBills
├── features/enterprise/
│   ├── index.tsx                                     # [MODIFY] 移除 Tabs 与账单查询/列表/详情弹窗，仅保留授信概览与用量
│   ├── bills.tsx                                     # [NEW] 个人企业账单页：空态判断、表格、分页、只读详情抽屉
│   ├── components/
│   │   ├── no-enterprise-card.tsx                    # [NEW] 未绑定企业空态卡片，授信页与账单页复用
│   │   └── self-bill-detail-sheet.tsx                # [NEW] 只读账单详情抽屉，调用 getEnterpriseSelfBill
│   └── __tests__/
│       ├── enterprise-self-page.test.tsx             # [MODIFY] 改为断言无 Bills 页签、仅展示用量
│       └── enterprise-self-bills-page.test.tsx       # [NEW] 表格渲染、翻页参数、只读抽屉、无企业空态
├── features/enterprise-bills/components/
│   ├── bill-detail-view.tsx                          # [NEW] 从管理员抽屉抽出的只读展示：指标、明细表、回款时间线
│   └── bill-detail-sheet.tsx                         # [MODIFY] 改为复用展示组件，管理员操作区保持原样
└── routeTree.gen.ts                                  # [MODIFY] 由构建生成，不手工编辑
```

## 关键结构

```ts
// components/layout/types.ts
type BaseNavItem = {
  requiredRole?: number
  /** 仅对管理员隐藏该菜单；不改变路由可访问性。 */
  hiddenForAdmin?: boolean
}
```

```ts
// features/enterprise-bills/components/bill-detail-view.tsx
interface BillDetailViewProps {
  detail: BillingStatementDetail
  /** 自助端不展示企业归属信息，默认展示 */
  showEnterprise?: boolean
}
```

## Agent Extensions

### Skill

- **frontend-code-review**
- Purpose: 对本次前端改动（菜单角色过滤、路由新增、授信页拆分、账单页与抽屉复用）按项目检查清单做最终复核
- Expected outcome: 输出可执行的复核结论，确认无重复实现、无越权入口、管理员账单页行为未变、类型与测试覆盖达标