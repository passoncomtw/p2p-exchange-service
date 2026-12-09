import { db } from './db'
import { respond } from './client'

export const dashboardApi = {
  summary: () => respond({
    ...db.orderStats,
    pendingWithdrawals: db.withdrawals.filter((w) => w.status === 'review'),
  }),
}
