import { EMPTY } from 'src/utils/format'

// 後端回賣方、買方的顯示名稱（商家為商戶名稱，手機號碼帳號已遮蔽）；缺少時退回使用者 ID
export const toOrderView = (order) => ({
  ...order,
  merchant: order.sellerName || (order.sellerId ? `#${order.sellerId}` : EMPTY),
  buyer: order.buyerName || (order.buyerId ? `#${order.buyerId}` : EMPTY),
  listing: order.listingId ? `#${order.listingId}` : EMPTY,
  // 放行逾時不是訂單狀態，僅供顯示
  displayStatus: order.releaseOverdue ? 'overdue' : order.status,
})
