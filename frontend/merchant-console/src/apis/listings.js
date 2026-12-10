import server from './index'
import { fetchAll, unwrap } from './response'

export const listingsApi = {
  list: (config) => fetchAll('/merchant/listings', undefined, config),
  create: (payload) => server.post('/merchant/listings', payload).then(unwrap),
  // 僅修改單價與單筆限額，只套用到之後成立的訂單
  update: (id, terms) => server.put(`/merchant/listings/${id}`, terms).then(unwrap),
  pause: (id) => server.put(`/merchant/listings/${id}/pause`).then(unwrap),
  resume: (id) => server.put(`/merchant/listings/${id}/resume`).then(unwrap),
  cancel: (id) => server.put(`/merchant/listings/${id}/cancel`).then(unwrap),
}
