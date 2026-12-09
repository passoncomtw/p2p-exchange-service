import server from './index'
import { fetchAll, unwrap } from './response'

// 後端固定只回傳本商家為賣方的訂單
export const ordersApi = {
  list: () => fetchAll('/merchant/orders'),
  get: (id) => server.get(`/merchant/orders/${id}`).then(unwrap),
  logs: (id) => server.get(`/merchant/orders/${id}/logs`).then(unwrap),
  confirm: (id) => server.put(`/merchant/orders/${id}/confirm`).then(unwrap),
}
