export const ALL = 'all'
// 依設計稿的狀態分頁；待付款與逾時取消的訂單只在「全部」出現
export const TABS = [ALL, 'paid', 'overdue', 'completed', 'cancelled']
export const SIDES = [ALL, 'sell', 'buy']

export const inTab = (order, tab) => {
  if (tab === ALL) return true
  return tab === 'overdue' ? order.releaseOverdue : order.status === tab
}

export const inSide = (order, side) => side === ALL || order.side === side

export const matchesKeyword = (order, keyword) => {
  const needle = keyword.trim().toLowerCase()
  return needle === '' || [order.orderNo, order.merchant, order.user].some((value) => value.toLowerCase().includes(needle))
}
