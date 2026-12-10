import server from './index'

// 付款異常：查詢權限同訂單查詢；標記已處理只記錄說明，不移動款項，處理人由後端取自登入 token
export const paymentAnomaliesApi = {
  // params: { status?: 'pending' | 'resolved', type?, limit, offset }；省略 status、type 為不篩選；回 { list, total }
  list: (params) => server.get('/backend/payment-anomalies', { params }).then((r) => r.data.data),
  // note 去除前後空白後 1 至 200 字
  resolve: (id, note) => server.post(`/backend/payment-anomalies/${id}/resolve`, { note }),
}
