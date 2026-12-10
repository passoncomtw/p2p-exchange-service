import server from './index'

// 付款異常（唯讀，權限同訂單查詢）；目前沒有處理狀態，列出全部紀錄，新到舊
export const paymentAnomaliesApi = {
  // params: { limit, offset }；回 { list, total }
  list: (params) => server.get('/backend/payment-anomalies', { params }).then((r) => r.data.data),
}
