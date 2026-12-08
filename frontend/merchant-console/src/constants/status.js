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

export const WITHDRAWAL_STATUS_TONE = {
  pending: 'warning',
  broadcasting: 'warning',
  confirmed: 'success',
  failed: 'neutral',
}
