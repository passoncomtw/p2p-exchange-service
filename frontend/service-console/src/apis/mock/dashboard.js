import { db } from './db'
import { respond } from './client'

export const dashboardApi = {
  summary: () => respond({
    ...db.orderStats,
    abnormalOrders: db.abnormalOrders,
    pendingWithdrawals: db.withdrawals.filter((w) => w.status === 'review'),
    pendingKycCount: db.kycs.filter((k) => k.status === 'review').length,
  }),
  notifyMerchant: (orderNo) => {
    const order = db.abnormalOrders.find((o) => o.orderNo === orderNo)
    order.timeline.push({ at: new Date().toISOString(), event: 'renotified' })
    return respond(order)
  },
}
