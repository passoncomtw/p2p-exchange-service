import { db } from './db'
import { respond } from './client'

const findById = (id) => db.merchants.find((m) => m.id === id)
const ownedBy = (name) => (record) => record.owner.startsWith(name)

export const merchantsApi = {
  list: () => respond(db.merchants),
  records: (id) => {
    const { name } = findById(id)
    return respond([
      ...db.withdrawals.filter(ownedBy(name)).map((w) => ({ id: w.id, kind: 'withdraw', time: w.time, amount: -w.amount, status: w.status })),
      ...db.deposits.filter(ownedBy(name)).map((d) => ({ id: d.id, kind: 'deposit', time: d.time, amount: d.usdt, status: d.status })),
    ])
  },
  setBanned: (id, banned) => {
    const merchant = findById(id)
    merchant.status = banned ? 'banned' : 'ok'
    if (banned) Object.assign(merchant, { listings: 0 })
    return respond(merchant)
  },
  isNameTaken: (name) => respond(db.merchants.some((m) => m.name === name)),
  create: ({ name, entity, contact, email }) => {
    const merchant = {
      id: db.merchants.length + 1, name, entity, contact, email,
      since: new Date().toLocaleDateString('en-US', { month: '2-digit', day: '2-digit' }),
      status: 'pending', listings: 0, locked: 0, activeOrders: 0,
    }
    db.merchants.unshift(merchant)
    return respond(merchant)
  },
}
