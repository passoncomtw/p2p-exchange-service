import { db } from './db'
import { respond } from './client'

const findByAccount = (account) => db.admins.find((a) => a.account === account)

export const adminsApi = {
  list: () => respond(db.admins),
  exists: (account) => respond(Boolean(findByAccount(account))),
  create: ({ account, name, role }) => {
    const admin = { account, name, role, twoFactor: false, lastLogin: null, active: true }
    db.admins.push(admin)
    return respond(admin)
  },
  setActive: (account, active) => {
    findByAccount(account).active = active
    return respond(findByAccount(account))
  },
  resetPassword: (account) => {
    findByAccount(account).resetSent = true
    return respond(findByAccount(account))
  },
}
