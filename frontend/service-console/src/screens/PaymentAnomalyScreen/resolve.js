import { canOperate } from 'src/utils/permissions'

export const PAGE_SIZE = 20
export const STATUS_TABS = ['pending', 'resolved', 'all']
export const ANOMALY_TYPES = ['late_payment', 'amount_mismatch', 'wrong_payment_type', 'callback_missing']
export const RESOLVE_NOTE_MAX_LENGTH = 200

// 與後端相同：去除前後空白後 1 至 200 字，超過不截斷
export const isValidResolveNote = (note) => {
  const length = Array.from(note.trim()).length
  return length > 0 && length <= RESOLVE_NOTE_MAX_LENGTH
}

// 只有待處理可標記；需訂單操作權限，信用卡充值（沒有 orderId）另需錢包操作權限。畫面控管只為使用體驗，實際授權由後端判斷
export const canResolveAnomaly = (role, anomaly) => (
  anomaly.status === 'pending'
  && canOperate(role, 'orders')
  && (anomaly.orderId ? true : canOperate(role, 'wallet'))
)

// 「全部」與未選類型不送出對應參數
export const listParams = ({ status, type, page }) => ({
  ...(status !== 'all' && { status }),
  ...(type && { type }),
  limit: PAGE_SIZE,
  offset: (page - 1) * PAGE_SIZE,
})
