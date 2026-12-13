export const ORDER_STATUS = {
  matched: { tone: 'warning' },
  paid: { tone: 'info' },
  pending: { tone: 'info' },
  overdue: { tone: 'overdue' },
  releasing: { tone: 'info' },
  completed: { tone: 'success' },
  cancelled: { tone: 'neutral' },
  timeout: { tone: 'neutral' },
}

export const LISTING_STATUS_TONE = {
  active: 'success',
  paused: 'warning',
  completed: 'neutral',
  cancelled: 'neutral',
}

export const DEPOSIT_STATUS_TONE = {
  pending: 'warning',
  confirmed: 'success',
  failed: 'danger',
}

// 後端對外提幣狀態：審核中、處理中、已完成、已駁回、失敗
export const WITHDRAWAL_STATUS_TONE = {
  reviewing: 'warning',
  processing: 'warning',
  completed: 'success',
  rejected: 'neutral',
  failed: 'neutral',
}

// 仍佔用額度（尚未完成或退回）的提幣狀態
export const IN_PROGRESS_WITHDRAWALS = ['reviewing', 'processing']
