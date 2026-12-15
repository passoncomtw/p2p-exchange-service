export const ALL = 'all'
// 依設計稿的狀態分頁；待付款與逾時取消的訂單只在「全部」出現；放行逾時的訂單只在「放行逾時」，與後端分頁一致
export const TABS = [ALL, 'paid', 'overdue', 'completed', 'cancelled']
export const SIDES = [ALL, 'sell', 'buy']

export const inTab = (order, tab) => {
  if (tab === ALL) return true
  if (tab === 'overdue') return order.releaseOverdue
  return order.status === tab && !order.releaseOverdue
}

export const inSide = (order, side) => side === ALL || order.side === side

export const matchesKeyword = (order, keyword) => {
  const needle = keyword.trim().toLowerCase()
  return needle === '' || [order.orderNo, order.merchant, order.user].some((value) => value.toLowerCase().includes(needle))
}
