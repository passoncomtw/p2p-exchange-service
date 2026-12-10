import server from './index'
import { unwrap } from './response'

// 後端固定只回傳本商家為賣方的訂單
export const ordersApi = {
  list: (params, config) => server.get('/merchant/orders', { ...config, params }).then(unwrap).then(({ list }) => list ?? []),
  summary: (config) => server.get('/merchant/orders/summary', config).then(unwrap),
  get: (id, config) => server.get(`/merchant/orders/${id}`, config).then(unwrap),
  logs: (id, config) => server.get(`/merchant/orders/${id}/logs`, config).then(unwrap),
  confirm: (id) => server.put(`/merchant/orders/${id}/confirm`).then(unwrap),
}
