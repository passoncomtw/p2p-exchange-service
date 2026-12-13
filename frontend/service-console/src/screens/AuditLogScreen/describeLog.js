import { EMPTY } from 'src/utils/format'

export const AUDIT_SOURCES = [
  'order_status_logs',
  'backend_login_logs',
  'listing_operation_logs',
  'merchant_operation_logs',
  'user_kyc_review_logs',
  'user_kyc_access_logs',
  'user_order_suspension_logs',
]

const operatorOf = (log) => log.operatorName || (log.operatorId != null ? `#${log.operatorId}` : EMPTY)
const transition = (before, after) => `${before || EMPTY} → ${after}`

// 七種來源的欄位不同，統一轉為「對象、動作、說明、操作人」四欄
const DESCRIBERS = {
  order_status_logs: (log, t) => ({
    target: t('audit.target.order', { id: log.orderId }),
    action: transition(
      log.fromStatus && t(`order.status.${log.fromStatus}`, log.fromStatus),
      t(`order.status.${log.toStatus}`, log.toStatus),
    ),
    detail: log.remark ?? '',
    operator: log.operatorType === 'admin' ? operatorOf(log) : t(`audit.operatorType.${log.operatorType}`, log.operatorType),
  }),
  backend_login_logs: (log, t) => ({
    target: log.username,
    action: log.success ? t('audit.login.success') : t('audit.login.failed', { reason: t(`audit.login.reason.${log.reason}`, log.reason) }),
    detail: log.forwardedFor ? `${log.ip}（${log.forwardedFor}）` : log.ip,
    operator: log.username,
  }),
  listing_operation_logs: (log, t) => ({
    target: t('audit.target.listing', { id: log.listingId }),
    action: t(`audit.listingAction.${log.action}`, log.action),
    detail: transition(log.statusBefore, log.statusAfter),
    operator: operatorOf(log),
  }),
  merchant_operation_logs: (log, t) => ({
    target: t('audit.target.merchant', { id: log.merchantId }),
    action: t(`audit.merchantAction.${log.action}`, log.action),
    detail: transition(log.statusBefore, log.statusAfter),
    operator: operatorOf(log),
  }),
  user_kyc_review_logs: (log, t) => ({
    target: t('audit.target.user', { id: log.userId }),
    action: t(`audit.kycAction.${log.action}`, log.action),
    detail: log.reason,
    operator: operatorOf(log),
  }),
  user_kyc_access_logs: (log, t) => ({
    target: t('audit.target.user', { id: log.userId }),
    action: t(`audit.kycResource.${log.resource}`, log.resource),
    detail: '',
    operator: operatorOf(log),
  }),
  user_order_suspension_logs: (log, t) => ({
    target: t('audit.target.user', { id: log.userId }),
    action: t(`audit.suspensionAction.${log.action}`, log.action),
    detail: log.reason,
    operator: operatorOf(log),
  }),
}

export const describeLog = (source, log, t) => ({ id: log.id, createdAt: log.createdAt, ...DESCRIBERS[source](log, t) })
