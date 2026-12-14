export const ORDER_STATUS_TONE = {
  matched: 'info',
  paid: 'info',
  releasing: 'info',
  overdue: 'alert',
  completed: 'success',
  cancelled: 'neutral',
  timeout: 'neutral',
}

// 掛單類型（後端 listingType / type）
export const LISTING_SIDE_TONE = { sell: 'sell', buy: 'buy' }

export const LISTING_STATUS_TONE = {
  active: 'success',
  paused: 'warning',
  completed: 'neutral',
  cancelled: 'danger',
}

// 後台下發列表的後端狀態值
export const WITHDRAWAL_STATUS_TONE = {
  pending_review: 'warning',
  approved: 'info',
  sending: 'info',
  broadcasting: 'info',
  confirmed: 'success',
  failed: 'danger',
  rejected: 'neutral',
}

// 後台法幣提領審核狀態
export const FIAT_WITHDRAWAL_STATUS_TONE = { pending: 'warning', approved: 'success', rejected: 'neutral' }

// 信用卡充值對外狀態（後端推導）
export const FIAT_DEPOSIT_STATUS_TONE = {
  waiting_payment: 'neutral',
  awaiting_result: 'waiting',
  credited: 'success',
  incomplete: 'incomplete',
  cancelled: 'neutral',
}

export const MERCHANT_STATUS_TONE = { active: 'success', pending: 'warning', suspended: 'danger' }

// 商家詳情的鏈上充值與下發紀錄（後端狀態值）
export const CHAIN_DEPOSIT_STATUS_TONE = { pending: 'warning', confirmed: 'success', failed: 'danger' }
// 商家詳情的下發紀錄為對外狀態：審核中、處理中、已完成、已駁回、失敗
export const CHAIN_WITHDRAWAL_STATUS_TONE = { reviewing: 'warning', processing: 'info', completed: 'success', rejected: 'neutral', failed: 'danger' }

export const KYC_STATUS_TONE = { pending: 'warning', approved: 'success', rejected: 'danger' }

export const ADMIN_ROLE_TONE = { super: 'info', cs: 'warning', finance: 'success' }
