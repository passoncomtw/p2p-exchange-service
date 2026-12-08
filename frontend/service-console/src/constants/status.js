export const ORDER_STATUS_TONE = {
  matched: 'warning',
  paid: 'info',
  releasing: 'info',
  overdue: 'danger',
  completed: 'success',
  cancelled: 'neutral',
  timeout: 'neutral',
}

export const LISTING_STATUS_TONE = {
  active: 'success',
  paused: 'warning',
  completed: 'neutral',
  cancelled: 'neutral',
}

export const WITHDRAWAL_STATUS_TONE = {
  review: 'warning',
  auto: 'success',
  done: 'success',
  rejected: 'neutral',
}

export const DEPOSIT_STATUS_TONE = {
  done: 'success',
  pending: 'neutral',
  waiting: 'warning',
  failed: 'danger',
}

export const MERCHANT_STATUS_TONE = { active: 'success', pending: 'warning', suspended: 'danger' }

// 商家詳情的鏈上充值與下發紀錄（後端狀態值）
export const CHAIN_DEPOSIT_STATUS_TONE = { pending: 'warning', confirmed: 'success', failed: 'danger' }
export const CHAIN_WITHDRAWAL_STATUS_TONE = { pending: 'warning', broadcasting: 'info', confirmed: 'success', failed: 'danger' }

export const KYC_STATUS_TONE = { pending: 'warning', approved: 'success', rejected: 'danger' }

export const ADMIN_ROLE_TONE = { super: 'info', cs: 'warning', finance: 'success' }
