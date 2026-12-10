import server from './index'

export const adminsApi = {
  list: () => server.get('/backend/admins').then((r) => r.data.data.list),
  // 回 { id, username, temporaryPassword }；臨時密碼只出現這一次
  create: ({ username, name, role }) => server.post('/backend/admins', { username, name, role }).then((r) => r.data.data),
  // 畫面只用於啟用與停用：changes 為 { status }
  update: (id, changes) => server.put(`/backend/admins/${id}`, changes),
  resetPassword: (id) => server.post(`/backend/admins/${id}/reset-password`).then((r) => r.data.data),
}
