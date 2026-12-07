import { db } from './db'
import { respond } from './client'

export const userOrderingApi = {
  suspendedIds: () => respond([...db.suspendedUserIds]),
  setSuspended: (id, suspended) => {
    if (suspended) db.suspendedUserIds.add(id)
    else db.suspendedUserIds.delete(id)
    return respond([...db.suspendedUserIds])
  },
}
