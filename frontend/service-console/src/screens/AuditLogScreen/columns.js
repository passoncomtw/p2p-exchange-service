import { EMPTY, formatDateTime } from 'src/utils/format'

// 與後端 GET /backend/audit-logs 的 source 一致，依分頁標籤顯示順序
export const SOURCES = [
  'order_status_logs',
  'backend_login_logs',
  'listing_operation_logs',
  'merchant_operation_logs',
  'user_kyc_access_logs',
  'user_kyc_review_logs',
  'user_order_suspension_logs',
]

// 自由文字（備註、原因）一律以純文字輸出，交由 React 轉義
const text = (value) => value || EMPTY

const timeColumn = (t) => ({ key: 'createdAt', label: t('auditLog.column.time'), mono: true, render: (r) => formatDateTime(r.createdAt) })

const adminOperatorColumn = (t) => ({
  key: 'operator',
  label: t('auditLog.column.operator'),
  render: (r) => r.operatorName || t('auditLog.adminId', { id: r.operatorId }),
})

const statusChange = (t, namespace) => (r) => {
  const label = (status) => (status ? t(`${namespace}.status.${status}`, { defaultValue: status }) : EMPTY)
  return `${label(r.statusBefore ?? r.fromStatus)} → ${label(r.statusAfter ?? r.toStatus)}`
}

const actionColumn = (t) => ({
  key: 'action',
  label: t('auditLog.column.action'),
  render: (r) => t(`auditLog.action.${r.action}`, { defaultValue: r.action }),
})

const userColumn = (t) => ({ key: 'userId', label: t('auditLog.column.user'), mono: true, render: (r) => t('auditLog.userId', { id: r.userId }) })

// 訂單狀態紀錄的操作人：只有管理員顯示名稱；買方、賣方為 App 使用者，只顯示 ID
const orderOperator = (t) => (r) => {
  const type = t(`auditLog.operatorType.${r.operatorType}`, { defaultValue: r.operatorType })
  if (r.operatorType === 'admin') return `${type}・${r.operatorName || t('auditLog.adminId', { id: r.operatorId })}`
  if (r.operatorId) return `${type}・${t('auditLog.userId', { id: r.operatorId })}`
  return type
}

const BUILDERS = {
  order_status_logs: (t) => [
    timeColumn(t),
    { key: 'orderId', label: t('auditLog.column.order'), mono: true, render: (r) => t('auditLog.targetId', { id: r.orderId }) },
    { key: 'statusChange', label: t('auditLog.column.statusChange'), render: statusChange(t, 'order') },
    { key: 'operator', label: t('auditLog.column.operator'), render: orderOperator(t) },
    { key: 'remark', label: t('auditLog.column.remark'), render: (r) => text(r.remark) },
  ],
  backend_login_logs: (t) => [
    timeColumn(t),
    { key: 'username', label: t('auditLog.column.account'), mono: true },
    {
      key: 'result',
      label: t('auditLog.column.result'),
      render: (r) => t(`auditLog.loginResult.${r.success ? 'success' : 'failed'}`),
    },
    {
      key: 'reason',
      label: t('auditLog.column.reason'),
      render: (r) => (r.reason ? t(`auditLog.loginReason.${r.reason}`, { defaultValue: r.reason }) : EMPTY),
    },
    { key: 'ip', label: t('auditLog.column.ip'), mono: true, render: (r) => text(r.ip) },
    { key: 'forwardedFor', label: t('auditLog.column.forwardedFor'), mono: true, render: (r) => text(r.forwardedFor) },
    { key: 'userAgent', label: t('auditLog.column.userAgent'), render: (r) => text(r.userAgent) },
  ],
  listing_operation_logs: (t) => [
    timeColumn(t),
    { key: 'listingId', label: t('auditLog.column.listing'), mono: true, render: (r) => t('auditLog.targetId', { id: r.listingId }) },
    actionColumn(t),
    { key: 'statusChange', label: t('auditLog.column.statusChange'), render: statusChange(t, 'listing') },
    adminOperatorColumn(t),
  ],
  merchant_operation_logs: (t) => [
    timeColumn(t),
    { key: 'merchantId', label: t('auditLog.column.merchant'), mono: true, render: (r) => t('auditLog.targetId', { id: r.merchantId }) },
    actionColumn(t),
    { key: 'statusChange', label: t('auditLog.column.statusChange'), render: statusChange(t, 'merchant') },
    adminOperatorColumn(t),
  ],
  user_kyc_access_logs: (t) => [
    timeColumn(t),
    userColumn(t),
    {
      key: 'resource',
      label: t('auditLog.column.resource'),
      render: (r) => t(`auditLog.resource.${r.resource}`, { defaultValue: r.resource }),
    },
    adminOperatorColumn(t),
  ],
  user_kyc_review_logs: (t) => [
    timeColumn(t),
    userColumn(t),
    actionColumn(t),
    { key: 'reason', label: t('auditLog.column.reason'), render: (r) => text(r.reason) },
    adminOperatorColumn(t),
  ],
  user_order_suspension_logs: (t) => [
    timeColumn(t),
    userColumn(t),
    actionColumn(t),
    { key: 'reason', label: t('auditLog.column.reason'), render: (r) => text(r.reason) },
    adminOperatorColumn(t),
  ],
}

export const columnsFor = (source, t) => BUILDERS[source](t)
