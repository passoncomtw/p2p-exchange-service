export const ALL = 'all'
// 下單即待放行（matched）；paid 為改版前已標記付款、仍可放行的舊訂單。逾時取消只在「全部」出現
const PENDING_RELEASE_STATUSES = ['matched', 'paid']
export const TABS = [ALL, 'pending', 'overdue', 'completed', 'cancelled']
export const SIDES = [ALL, 'sell', 'buy']

export const inTab = (order, tab) => {
  if (tab === ALL) return true
  if (tab === 'overdue') return order.releaseOverdue
  if (tab === 'pending') return PENDING_RELEASE_STATUSES.includes(order.status) && !order.releaseOverdue
  return order.status === tab
}

export const inSide = (order, side) => side === ALL || order.side === side

export const matchesKeyword = (order, keyword) => {
  const needle = keyword.trim().toLowerCase()
  return needle === '' || [order.orderNo, order.merchant, order.user].some((value) => value.toLowerCase().includes(needle))
}
