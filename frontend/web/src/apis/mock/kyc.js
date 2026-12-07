import { db } from './db'
import { respond } from './client'

export const kycApi = {
  list: () => respond(db.kycs),
  review: (uid, status, reason = '') => {
    const application = db.kycs.find((k) => k.uid === uid)
    Object.assign(application, { status, reason })
    return respond(application)
  },
}
