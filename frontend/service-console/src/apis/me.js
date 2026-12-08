import server from './index'

export const meApi = {
  // 回傳 { username, role }，取自後台 JWT
  account: () => server.get('/backend/dashboard').then((r) => r.data.data),
}
