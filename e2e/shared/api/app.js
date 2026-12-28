import { createAppPassword, createKycSubmission, createPhone } from '../data.js'
import { approveKyc } from './backoffice.js'
import { apiClient } from './client.js'

// App 使用者 API：用於前置資料與結果核對，被測的操作本身走畫面

export const registerAppUser = ({ phone, password }) =>
  apiClient.post('/app/auth/register', { phone, password, agreedTerms: true })

export const loginAppUser = ({ phone, password }) =>
  apiClient.post('/app/auth/login', { username: phone, password }).then((data) => data.access_token)

export const getWallet = async (token, currency) => {
  const { list } = await apiClient.get('/app/wallets', token)
  const wallet = list.find((w) => w.currency === currency)
  if (!wallet) throw new Error(`找不到 ${currency} 錢包`)
  return wallet
}

export const getAvailableBalance = (token, currency) => getWallet(token, currency).then((wallet) => wallet.availableBalance)

/** 註冊本次使用的新會員；回傳帳密、會員 ID 與 token */
export const createAppUser = async () => {
  const credentials = { phone: createPhone(), password: createAppPassword() }
  const { user } = await registerAppUser(credentials)
  return { ...credentials, id: user.id, token: await loginAppUser(credentials) }
}

/** 送出實名資料並由營運後台核准 */
export const passKyc = async (adminToken, user) => {
  await apiClient.post('/app/kyc', createKycSubmission(), user.token)
  await approveKyc(adminToken, user.id)
}

export const createOrder = (token, { listingId, fiatAmount }) =>
  apiClient.post('/app/orders', { listingId, fiatAmount }, token)

export const getLatestOrder = async (token) => {
  const { list } = await apiClient.get('/app/orders?limit=1', token)
  if (!list.length) throw new Error('找不到使用者的訂單')
  return list[0]
}

export const listLedgers = (token, currency) =>
  apiClient.get(`/app/wallets/${currency}/ledgers?limit=100`, token).then((data) => data.list)

export const createFiatDeposit = (token, { amount, method }) =>
  apiClient.post('/app/wallets/fiat/deposit', { amount, method }, token)

export const getFiatDeposit = (token, id) => apiClient.get(`/app/wallets/fiat/deposits/${id}`, token)
