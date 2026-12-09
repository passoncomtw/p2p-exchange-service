import server from './index'

export const listingsApi = {
  list: (params) => server.get('/backend/listings', { params }).then((r) => r.data.data),
  // 僅超級管理員
  forceCancel: (id) => server.post(`/backend/listings/${id}/force-cancel`),
}
