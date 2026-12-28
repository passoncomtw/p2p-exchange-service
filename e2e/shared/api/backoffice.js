import { env } from '../config/env.js'
import { apiClient } from './client.js'

// 營運後台 API：只用於建立前置資料

export const loginAdmin = () =>
  apiClient.post('/backend/auth/login', env.admin).then((data) => data.token)

export const depositToMember = (token, memberId, { currency = 'USDT', amount }) =>
  apiClient.post(`/backend/members/${memberId}/deposit`, { currency, amount }, token)

export const approveKyc = (token, memberId) => apiClient.post(`/backend/kyc/${memberId}/approve`, {}, token)

export const createMerchantAccount = (token, merchant) => apiClient.post('/backend/merchants', merchant, token)
