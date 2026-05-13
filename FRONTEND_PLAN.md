# 企业前端运营模块改造方案

## Summary

前端可以开始改造，但不要直接只做页面：当前 CMP 后端已覆盖账户单体、令牌、资费、账单生成/详情/ack，但缺少“账户列表”和“企业用量列表”这两个运营页必需的只读接口。因此前端阶段按“补齐只读 API + 管理员企业运营页 + 企业用户侧入口收敛”推进，不进入营销页或无关重构。

## Key Changes

- **补齐前端必需的后端只读接口**
  - 新增 `GET /api/enterprise/cmp/accounts`：支持分页、关键词、状态筛选，返回企业账户及基础汇总字段。
  - 新增 `GET /api/enterprise/cmp/usages`：支持 `cmp_account_id`、模型、时间范围、分页筛选，返回企业请求级用量、金额分、token、结算错误标记。
  - 保持所有企业 CMP 路由继续使用 `AdminAuth()`；写接口继续带 `Idempotency-Key`，读接口不需要。

- **新增管理员企业运营模块**
  - 在 `web/default/src/features/enterprise/` 新建企业功能域，包含 `api.ts`、`types.ts`、格式化工具、表格列、provider、dialogs/drawers。
  - 新增路由 `/enterprise/accounts`、`/enterprise/tariffs`、`/enterprise/bills`、`/enterprise/usages`，全部按现有 `ROLE.ADMIN` 前端守卫。
  - 侧边栏 Admin 分组新增 `Enterprise` 入口，默认进账户页，并支持账单、资费、用量子页导航。

- **企业账户页**
  - 表格展示 `cmp_account_id`、绑定用户、企业用户 ID、状态、宽限期、超额上限、当前超额、创建/更新时间。
  - 支持开通、关闭、查看详情、授权模型维护。
  - 详情抽屉展示已授权模型、可用模型、企业令牌列表，并提供令牌创建、更新、禁用、删除操作。
  - 令牌表单复用普通 API Key 的模型限制语义，但模型下拉只使用 `GET /api/enterprise/cmp/accounts/:cmp_account_id/available-models`。

- **企业资费页**
  - 表格按账户、模型、类型、状态、币种、包量、已用、输入价、输出价、超套价、有效期展示。
  - 支持创建/更新/禁用资费；状态和类型使用固定选项：`prepaid/pending/active`、`paygo/enabled`、`disabled/expired`。
  - 对重复有效资费冲突直接展示后端错误，不在前端做不完整的唯一性模拟。

- **企业账单页**
  - 表格展示账期、账户、状态、总金额分、总 token、确认时间。
  - 支持账单详情弹窗，详情按账户、模型、资费维度展示明细。
  - 支持 ack；已 ack 账单禁用重算入口。
  - 保留管理员补账入口：默认生成最近一个已结束账期，可选账户、账期、`void_and_regenerate`，默认不覆盖已有未确认账单。

- **企业用量页**
  - 表格展示请求级企业用量：账户、用户、token、渠道、模型、输入/输出/总 token、金额分、时间、request id。
  - 展示 `enterprise_settlement_error` 或结算异常状态，便于和账单对账。
  - 金额统一按人民币分格式化，旧 `quota` 仅作为兼容字段展示或隐藏，不混作企业金额。

- **普通企业用户侧收敛**
  - 在 `/api/user/self` 响应中补充只读企业状态字段，例如 `enterprise_account` 或 `is_enterprise_user`。
  - 企业用户隐藏或只读化钱包、充值、订阅入口；API Key、模型广场、Playground 继续依赖既有 `/api/user/models` 过滤结果。
  - 用量日志已有 `billing_source=enterprise` 时，在详情里明确显示企业结算来源和企业金额/异常字段。

- **i18n 与 UI 约定**
  - 所有新增文案使用 `t('English key')`。
  - 补齐 `en/zh/fr/ja/ru/vi` 六个 locale。
  - 使用现有 `SectionPageLayout`、`DataTablePage`、drawer/dialog/table 组合；不新增营销式页面，不做大面积主题改动。

## Test Plan

- `web/default` 下运行：
  - `bun run typecheck`
  - `bun run build`
  - `bun run i18n:sync`
- 手工验收：
  - 管理员可进入企业账户、资费、账单、用量页面。
  - 账户开通/关闭、授权模型、企业令牌创建/更新/禁用/删除可用。
  - 资费创建/禁用、重复有效资费冲突提示正确。
  - 账单生成、详情、ack、ack 后禁止重算表现正确。
  - 企业用户登录后钱包/充值/订阅入口隐藏或只读，模型列表和 Playground 只出现可调用模型。

## Assumptions

- 本阶段仍只做 `web/default`，不改 `web/classic`。
- 企业运营页面向管理员，普通企业用户只做入口收敛和可见范围控制。
- “企业用量”需要新增只读 CMP API；否则只能做账单明细页，无法完整展示请求级用量。
- 前端不重新实现企业准入和计费规则，只展示后端返回状态并提交管理员操作。
