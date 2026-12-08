import { EMPTY } from 'src/utils/format'

const TIMELINE_FIELDS = [
  ['createdAt', 'created'],
  ['paidAt', 'paid'],
  ['confirmedAt', 'released'],
  ['cancelledAt', 'cancelled'],
]

// 後端未提供商家名稱：以使用者 ID 代替名稱
export const toOrderView = (order) => ({
  ...order,
  merchant: order.sellerId ? `#${order.sellerId}` : EMPTY,
  buyer: order.buyerId ? `#${order.buyerId}` : EMPTY,
  listing: order.listingId ? `#${order.listingId}` : EMPTY,
  timeline: TIMELINE_FIELDS
    .filter(([field]) => order[field])
    .map(([field, event]) => ({ at: order[field], event })),
})
