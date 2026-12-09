import { db } from './db'
import { respond } from './client'

export const walletApi = {
  listDeposits: () => respond(db.deposits),
}
