// 路由表：契约样本的 request 路径必须能落到这里，否则生成器直接失败。
// 与 server/internal/controller/router.go 一一对应；新增接口时两边一起加。
export const ROUTES = [
  // 通用
  { method: 'GET', path: '/healthz', name: 'Health' },

  // 账号
  { method: 'POST', path: '/api/v1/auth/register', name: 'AuthRegister' },
  { method: 'POST', path: '/api/v1/auth/login', name: 'AuthLogin' },
  { method: 'POST', path: '/api/v1/auth/refresh', name: 'AuthRefresh' },
  { method: 'POST', path: '/api/v1/auth/logout', name: 'AuthLogout' },
  { method: 'GET', path: '/api/v1/auth/signup-policy', name: 'AuthSignupPolicy' },
  { method: 'POST', path: '/api/v1/auth/password/forgot', name: 'AuthPasswordForgot' },
  { method: 'POST', path: '/api/v1/auth/password/reset', name: 'AuthPasswordReset' },
  { method: 'POST', path: '/api/v1/auth/password/change', name: 'AuthPasswordChange' },
  { method: 'GET', path: '/api/v1/me', name: 'Me' },
  { method: 'DELETE', path: '/api/v1/me', name: 'MeDelete' },
  { method: 'PATCH', path: '/api/v1/me/preferences', name: 'MePreferences' },
  { method: 'POST', path: '/api/v1/me/invite-upgrade', name: 'MeInviteUpgrade' },

  // Key
  { method: 'GET', path: '/api/v1/keys', name: 'KeysList' },
  { method: 'POST', path: '/api/v1/keys', name: 'KeysCreate' },
  { method: 'PATCH', path: '/api/v1/keys/:key_id', name: 'KeysPatch' },
  { method: 'DELETE', path: '/api/v1/keys/:key_id', name: 'KeysDelete' },

  // 积分
  { method: 'GET', path: '/api/v1/credits/balance', name: 'CreditsBalance' },
  { method: 'GET', path: '/api/v1/credits/ledger', name: 'CreditsLedger' },
  { method: 'GET', path: '/api/v1/credits/consume', name: 'CreditsConsume' },
  { method: 'POST', path: '/api/v1/credits/recharge', name: 'CreditsRecharge' },
  { method: 'GET', path: '/api/v1/orders/:order_id', name: 'OrdersGet' },

  // 批次
  { method: 'POST', path: '/api/v1/batches', name: 'BatchesCreate' },
  { method: 'GET', path: '/api/v1/batches', name: 'BatchesList' },
  { method: 'GET', path: '/api/v1/batches/:batch', name: 'BatchesDetail' },
  { method: 'PATCH', path: '/api/v1/batches/:batch', name: 'BatchesPatch' },
  { method: 'POST', path: '/api/v1/batches/:batch/tasks', name: 'BatchesIntake' },
  { method: 'POST', path: '/api/v1/batches/:batch/pause', name: 'BatchesPause' },
  { method: 'POST', path: '/api/v1/batches/:batch/resume', name: 'BatchesResume' },
  { method: 'POST', path: '/api/v1/batches/:batch/stop', name: 'BatchesStop' },
  { method: 'GET', path: '/api/v1/batches/:batch/tasks', name: 'TasksList' },
  { method: 'GET', path: '/api/v1/batches/:batch/export-data', name: 'ExportData' },
  { method: 'GET', path: '/api/v1/batches/:batch/stats', name: 'ExportStats' },

  // 标注任务
  { method: 'GET', path: '/api/v1/tasks', name: 'TasksGetByFact' },
  { method: 'GET', path: '/api/v1/tasks/:task', name: 'TasksGet' },
  { method: 'PATCH', path: '/api/v1/tasks/:task', name: 'TasksPatch' },
  { method: 'DELETE', path: '/api/v1/tasks/:task', name: 'TasksDelete' },
  { method: 'GET', path: '/api/v1/tasks/:task/versions', name: 'TasksVersions' },
  { method: 'POST', path: '/api/v1/tasks/:task/retry', name: 'TasksRetry' },
  { method: 'POST', path: '/api/v1/tasks/:task/recheck', name: 'TasksRecheck' },

  // 反馈
  { method: 'POST', path: '/api/v1/feedback', name: 'FeedbackSubmit' },

  // 管理端
  { method: 'GET', path: '/admin/v1/metrics', name: 'AdminMetrics' },
  { method: 'GET', path: '/admin/v1/provider-quota', name: 'AdminProviderQuota' },
  { method: 'POST', path: '/admin/v1/provider-quota/fallback', name: 'AdminProviderFallback' },
  { method: 'GET', path: '/admin/v1/tool-usage', name: 'AdminToolUsage' },
  { method: 'GET', path: '/admin/v1/tool-calls', name: 'AdminToolCalls' },
  { method: 'GET', path: '/admin/v1/model-calls', name: 'AdminModelCalls' },
  { method: 'GET', path: '/admin/v1/cost-summary', name: 'AdminCostSummary' },
  { method: 'POST', path: '/admin/v1/credits/grant', name: 'AdminGrantCredits' },
  { method: 'GET', path: '/admin/v1/reconcile', name: 'AdminReconcile' },
  { method: 'GET', path: '/admin/v1/users', name: 'AdminUsers' },
  { method: 'GET', path: '/admin/v1/users/:user_id', name: 'AdminUserDetail' },
  { method: 'PATCH', path: '/admin/v1/users/:user_id', name: 'AdminUserPatch' },
  { method: 'POST', path: '/admin/v1/users/:user_id/password-reset', name: 'AdminUserPasswordReset' },
  { method: 'GET', path: '/admin/v1/batches', name: 'AdminBatches' },
  { method: 'GET', path: '/admin/v1/tasks', name: 'AdminTasks' },
  { method: 'GET', path: '/admin/v1/tasks/:task_id', name: 'AdminTaskDetail' },
  { method: 'GET', path: '/admin/v1/invite-codes', name: 'AdminInviteCodes' },
  { method: 'POST', path: '/admin/v1/invite-codes', name: 'AdminInviteCreate' },
  { method: 'PATCH', path: '/admin/v1/invite-codes/:id', name: 'AdminInviteDisable' },
  { method: 'GET', path: '/admin/v1/signup-policy', name: 'AdminSignupPolicy' },
  { method: 'PATCH', path: '/admin/v1/signup-policy', name: 'AdminSignupPolicyPatch' },
  { method: 'GET', path: '/admin/v1/signup-risk-events', name: 'AdminRiskEvents' },
  { method: 'GET', path: '/admin/v1/prompt-versions', name: 'AdminPromptVersions' },
  { method: 'POST', path: '/admin/v1/prompt-versions', name: 'AdminPromptCreate' },
  { method: 'PATCH', path: '/admin/v1/prompt-versions/:id', name: 'AdminPromptUpdate' },
  { method: 'POST', path: '/admin/v1/prompt-versions/:id/activate', name: 'AdminPromptActivate' },
  { method: 'POST', path: '/admin/v1/prompt-versions/:id/rollback', name: 'AdminPromptRollback' },
  { method: 'POST', path: '/admin/v1/prompt-versions/:id/preview', name: 'AdminPromptPreview' },
  { method: 'GET', path: '/admin/v1/domain-rules', name: 'AdminDomainRules' },
  { method: 'PATCH', path: '/admin/v1/domain-rules/:id', name: 'AdminDomainRulePatch' },
  { method: 'GET', path: '/admin/v1/fetch-cache', name: 'AdminFetchCache' },
  { method: 'DELETE', path: '/admin/v1/fetch-cache/:url_hash', name: 'AdminFetchCacheDelete' },
  { method: 'GET', path: '/admin/v1/task-budget', name: 'AdminTaskBudget' },
  { method: 'PATCH', path: '/admin/v1/task-budget', name: 'AdminTaskBudgetPatch' },
  { method: 'GET', path: '/admin/v1/audit', name: 'AdminAudit' },
];
