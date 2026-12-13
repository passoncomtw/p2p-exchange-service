import server from './index'
import { unwrap } from './response'

// 後端固定只回傳本商家掛單的訂單（賣幣掛單本人為賣方、買幣掛單本人為買方）；status 可逗號分隔多個狀態
export const ordersApi = {
  list: (params, config) => server.get('/merchant/orders', { ...config, params }).then(unwrap).then(({ list }) => list ?? []),
  summary: (config) => server.get('/merchant/orders/summary', config).then(unwrap),
  get: (id, config) => server.get(`/merchant/orders/${id}`, config).then(unwrap),
  confirm: (id) => server.put(`/merchant/orders/${id}/confirm`).then(unwrap),
}
