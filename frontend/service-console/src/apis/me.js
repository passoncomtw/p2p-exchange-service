import server from './index'

export const meApi = {
  // { id, username, name, role, mustChangePassword, recentLogins }
  profile: () => server.get('/backend/me').then((r) => r.data.data),
  // 成功回 { token, expiresIn }；舊 token 立即失效
  changePassword: ({ currentPassword, newPassword }) =>
    server.put('/backend/me/password', { currentPassword, newPassword }).then((r) => r.data.data),
}
