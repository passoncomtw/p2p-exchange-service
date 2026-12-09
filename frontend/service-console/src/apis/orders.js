import server from './index'

export const ordersApi = {
  list: (params) => server.get('/backend/orders', { params }).then((r) => r.data.data),
  detail: (id) => server.get(`/backend/orders/${id}`).then((r) => r.data.data),
  remind: (id) => server.post(`/backend/orders/${id}/remind`),
  // 僅超級管理員
  forceCancel: (id, reason) => server.post(`/backend/orders/${id}/force-cancel`, { reason }),
}
