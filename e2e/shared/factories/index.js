import { apiClient } from '../api/client.js'
import { appLogin } from '../api/auth.js'
import { env } from '../config/env.js'

// 以 runId 為前綴建立一個 app 使用者並取得 token
// 目前 App 使用固定測試帳號，待後端提供測試資料建立端點後擴充
export const createAppSession = async () => {
  const token = await appLogin(env.app.username, env.app.password)
  return { token }
}

// 建立測試掛單（需要 App token）
// payload 範例：{ type: 'sell', cryptoCurrency: 'USDT', fiatCurrency: 'TWD', amount: '100', price: '31.5', ... }
export const createListing = (token, payload) =>
  apiClient.post('/app/listings', payload, token)

// 建立測試訂單（需要 App token）
// payload 範例：{ listingId: '...', amount: '50' }
export const createOrder = (token, payload) =>
  apiClient.post('/app/orders', payload, token)

// 取消訂單（後台管理員執行，待後端確認路徑後更新）
export const cancelOrderAsAdmin = (adminToken, orderId) =>
  apiClient.put(`/backend/orders/${orderId}/cancel`, {}, adminToken)

// 查詢訂單狀態（後台）
export const getOrderAsAdmin = (adminToken, orderId) =>
  apiClient.get(`/backend/orders/${orderId}`, adminToken)
