---
name: issue-bill-current-period-guard
overview: 仅前端控制 /enterprise-bills 的「发出账单」按钮：草稿账期结束时间还没到（即当前自然月及以后）时禁用按钮，账期结束后（如下月 1 日起）恢复可用；接口层保持现状，不做服务端拦截。
todos:
  - id: disable-issue-button
    content: 在账单详情抽屉按账期结束时间禁用发出按钮并显示提示
    status: completed
  - id: add-i18n-hint
    content: 为禁用提示补充 7 个语言的 i18n key
    status: completed
    dependencies:
      - disable-issue-button
  - id: tests-and-verify
    content: 补充页面用例并运行 vitest、类型检查、lint 与格式检查
    status: completed
    dependencies:
      - add-i18n-hint
---

## 产品概述

在 `/enterprise-bills` 的账单详情抽屉中控制「发出账单」按钮：当前自然月及以后的账期不能发出，账期结束后的下月起可以发出。

## 核心功能

- 草稿账单的账期结束时间未到时，「发出账单」按钮置灰不可点击，并显示说明文案。
- 账期结束时间到达后（例如 11 月账期到 12 月 1 日 00:00:00），按钮恢复可用。
- 账期按自然月判断，与企业结算日 `settlement_day` 无关。
- 仅控制前端按钮，不修改后端接口；直接调用 `POST /api/enterprise-bills/:id/issue` 仍可发出。

## 边界说明

- 历史草稿若由旧日期控件生成，`period_end` 可能是月末 `00:00:00`，会比新口径提前约一天变为可发出；属于既有数据口径问题，本次不处理。

## 技术栈

沿用现有技术栈：React 19、TypeScript、`react-i18next`、Vitest、oxlint、oxfmt；不新增依赖，不涉及后端、数据库或接口变更。

## 实现方案

在 `BillDetailSheet` 中直接用账单已有的 `statement.period_end`（Unix 秒）与当前时间比较：账期结束时间不晚于当前时间时才允许发出，因此无需前端计算企业时区或了解 `settlement_day`。按钮沿用现有 `disabled={busy}` 模式，扩展为同时受账期结束状态控制；不可发出时在按钮附近展示一行说明文字。

关键决策：

- 用户明确要求「仅前端禁用按钮」，因此服务端 `IssueEnterpriseBill` / `IssueEnterpriseStatement` 保持原样，避免超范围改动。
- 比较边界使用 `period_end * 1000` 与 `Date.now()`，等于时视为已结束，对应 12 月 1 日 00:00:00 即可发出。
- 新提示文案必须作为 i18n key 加入全部 7 个 locale 文件，遵循项目现有 flat JSON key 规则。

## 实现注意事项

- `getBill` 与 `issueBill` 的 mock 需提到 `vi.hoisted`，便于在测试中控制详情数据和断言调用。
- 测试时间用当前时间戳前后偏移构造，避免依赖具体日期或时区。
- locale 文件只精确插入新 key 行，不整文件重写，不做任何 `git checkout --` 批量回滚。
- 不执行 `bun run build`。

## 目录结构

```
new-api-enterprise/
└── web/src/
    ├── features/enterprise-bills/
    │   ├── components/bill-detail-sheet.tsx
    │   │   # [MODIFY] 根据 period_end 计算账期是否已结束；
    │   │   #          扩展「发出账单」按钮的 disabled 条件；
    │   │   #          草稿且未结束时展示 i18n 提示文案。
    │   └── __tests__/enterprise-bills-page.test.tsx
    │       # [MODIFY] hoist getBill / issueBill；
    │       #          新增「未来账期禁用发出」与「已结束账期可发出」用例。
    └── i18n/locales/{en,zh,zh-TW,fr,ru,ja,vi}.json
        # [MODIFY] 新增禁用说明所需的 i18n key，en 为英文源文本，其余补全译文。
```