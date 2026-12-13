import { EMPTY } from 'src/utils/format'

const RETURNED_STATUSES = ['cancelled', 'timeout']

const nameOrId = (name, id) => name || (id ? `#${id}` : EMPTY)

// 後端回賣方、買方的顯示名稱（商家為商戶名稱，手機號碼帳號已遮蔽）；缺少時退回使用者 ID。
// 掛單擁有者為商家：賣幣掛單的商家是賣方，買幣掛單的商家是買方。
export const toOrderView = (order) => {
  const side = order.listingType === 'buy' ? 'buy' : 'sell'
  const seller = nameOrId(order.sellerName, order.sellerId)
  const buyer = nameOrId(order.buyerName, order.buyerId)
  return {
    ...order,
    side,
    merchant: side === 'buy' ? buyer : seller,
    user: side === 'buy' ? seller : buyer,
    listing: order.listingId ? `#${order.listingId}` : EMPTY,
    // 放行逾時不是訂單狀態，僅供顯示
    displayStatus: order.releaseOverdue ? 'overdue' : order.status,
    // 額度流向為示意文字：取消與逾時取消時額度退回（後端 orderallocation.ReleaseInTx）
    flow: RETURNED_STATUSES.includes(order.status) ? `${side}Returned` : side,
  }
}
