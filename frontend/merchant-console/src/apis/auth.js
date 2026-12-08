import server from 'src/apis/index'

// 後端沒有商家角色，商家帳號沿用 App 的登入
export const loginApi = (payload) =>
  server.post('/app/auth/login', payload)
