import server from './index'
import { fetchAll, unwrap } from './response'

export const listingsApi = {
  list: () => fetchAll('/merchant/listings'),
  create: (payload) => server.post('/merchant/listings', payload).then(unwrap),
  cancel: (id) => server.put(`/merchant/listings/${id}/cancel`).then(unwrap),
}
