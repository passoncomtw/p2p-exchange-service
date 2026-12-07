import { db } from './db'
import { respond } from './client'

export const walletApi = {
  listWithdrawals: () => respond(db.withdrawals),
  listDeposits: () => respond(db.deposits),
  review: (id, approved) => {
    const withdrawal = db.withdrawals.find((w) => w.id === id)
    withdrawal.status = approved ? 'done' : 'rejected'
    db.ledger.unshift({
      id: `R-${id}`,
      time: withdrawal.time,
      wallet: withdrawal.owner,
      type: approved ? 'withdraw' : 'withdrawRejected',
      available: approved ? 0 : withdrawal.amount,
      locked: -withdrawal.amount,
      ref: id,
    })
    return respond(withdrawal)
  },
}
