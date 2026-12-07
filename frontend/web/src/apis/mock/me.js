import { db } from './db'
import { respond } from './client'

export const meApi = {
  profile: () => respond({
    ...db.admins.find((a) => a.self),
    logins: [
      { time: '10/17 09:02', device: '192.0.2.10 · Chrome' },
      { time: '10/16 08:55', device: '192.0.2.10 · Chrome' },
      { time: '10/15 09:10', device: '192.0.2.24 · Safari' },
    ],
  }),
  changePassword: () => respond(true),
}
