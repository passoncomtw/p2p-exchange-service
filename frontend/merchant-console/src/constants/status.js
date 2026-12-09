// tab 為訂單列表的分頁歸屬
export const ORDER_STATUS = {
  matched: { tone: 'warning', tab: 'pending' },
  paid: { tone: 'info', tab: 'paid' },
  overdue: { tone: 'overdue', tab: 'paid' },
  releasing: { tone: 'info', tab: 'all' },
  completed: { tone: 'success', tab: 'done' },
  cancelled: { tone: 'neutral', tab: 'all' },
  timeout: { tone: 'neutral', tab: 'all' },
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
