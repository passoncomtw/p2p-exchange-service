import server from './index'

// 付款異常（權限同訂單）；處理只記錄處理人與說明，不移動款項
export const paymentAnomaliesApi = {
  // params: { status: 'pending' | 'resolved' | '', type, limit, offset }；回 { list, total }
  list: (params) => server.get('/backend/payment-anomalies', { params }).then((r) => r.data.data),
  resolve: (id, note) => server.post(`/backend/payment-anomalies/${id}/resolve`, { note }),
}
