import server from './index'
import { fetchAll, unwrap } from './response'

export const listingsApi = {
  list: () => fetchAll('/app/listings/mine', { type: 'sell' }),
  create: (payload) => server.post('/app/listings', payload).then(unwrap),
  cancel: (id) => server.put(`/app/listings/${id}/cancel`).then(unwrap),
}
