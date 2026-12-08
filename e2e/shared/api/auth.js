import { apiClient } from './client.js'

// 後台管理員登入，回傳 token
export const backendLogin = (username, password) =>
  apiClient.post('/backend/auth/login', { username, password }).then((data) => data.token)

// App 使用者登入，回傳 token
export const appLogin = (username, password) =>
  apiClient.post('/app/auth/login', { username, password }).then((data) => data.token)
