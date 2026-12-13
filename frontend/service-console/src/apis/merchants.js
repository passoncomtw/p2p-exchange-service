import server from './index'

const unwrap = (response) => response.data.data

// 僅超級管理員可用。開通與重設密碼的回應含一次性臨時密碼，只在對話框顯示一次，不保存。
export const merchantsApi = {
  // params：{ status, limit, offset }；回 { list, total }
  list: (params) => server.get('/backend/merchants', { params }).then(unwrap),
  // 回基本資料、stats 與最近充值、下發紀錄
  detail: (id) => server.get(`/backend/merchants/${id}`).then(unwrap),
  create: ({ name, legalEntity, taxId, contactName, contactPhone, loginEmail }) =>
    server.post('/backend/merchants', { name, legalEntity, taxId, contactName, contactPhone, loginEmail }).then(unwrap),
  suspend: (id) => server.post(`/backend/merchants/${id}/suspend`),
  resume: (id) => server.post(`/backend/merchants/${id}/resume`),
  // 回 { id, loginEmail, status, temporaryPassword }
  resetPassword: (id) => server.post(`/backend/merchants/${id}/reset-password`).then(unwrap),
  resetTotp: (id) => server.post(`/backend/merchants/${id}/reset-totp`),
}
