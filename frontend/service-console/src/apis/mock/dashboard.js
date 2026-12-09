import { db } from './db'
import { respond } from './client'

export const dashboardApi = {
  summary: () => respond({ ...db.orderStats }),
}
