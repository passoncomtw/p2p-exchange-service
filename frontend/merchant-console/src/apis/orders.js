import server from './index'
import { fetchAll, unwrap } from './response'

export const ordersApi = {
  list: () => fetchAll('/app/orders', { role: 'seller' }),
  confirm: (id) => server.put(`/app/orders/${id}/confirm`).then(unwrap),
}
