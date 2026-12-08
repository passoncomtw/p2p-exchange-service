import { db } from './db'
import { respond } from './client'

export const settingsApi = {
  get: () => respond(db.settings),
  save: (values) => {
    db.settings = { ...values }
    return respond(db.settings)
  },
}
