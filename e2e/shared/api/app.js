import { apiClient } from './client.js'

// App 使用者 API：用於前置資料與結果核對，被測的操作本身走畫面

export const registerAppUser = ({ phone, password }) =>
  apiClient.post('/app/auth/register', { phone, password, agreedTerms: true })

export const loginAppUser = ({ phone, password }) =>
  apiClient.post('/app/auth/login', { username: phone, password }).then((data) => data.access_token)

export const getAvailableBalance = async (token, currency) => {
  const { list } = await apiClient.get('/app/wallets', token)
  const wallet = list.find((w) => w.currency === currency)
  if (!wallet) throw new Error(`找不到 ${currency} 錢包`)
  return wallet.availableBalance
}
