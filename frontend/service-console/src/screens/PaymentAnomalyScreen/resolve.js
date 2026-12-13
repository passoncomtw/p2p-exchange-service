import { LEVEL } from 'src/utils/permissions'

// 處理說明：去除前後空白後 1-200 字（與後端 service/payment_anomaly 一致）
export const RESOLVE_NOTE_MAX_LENGTH = 200
export const isResolveNote = (value) => {
  const length = [...value.trim()].length
  return length > 0 && length <= RESOLVE_NOTE_MAX_LENGTH
}

// 沒有訂單編號的是充值訂單的異常，後端另需錢包操作權限
export const canResolveAnomaly = (anomaly, { ordersLevel, walletLevel }) => (
  anomaly.status === 'pending'
  && ordersLevel === LEVEL.full
  && (anomaly.orderId != null || walletLevel === LEVEL.full)
)
