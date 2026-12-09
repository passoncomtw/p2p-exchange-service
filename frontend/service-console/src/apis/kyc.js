import server from './index'

// 實名審核（超級管理員與客服）。詳情與照片的每次查看都會由後端寫入查看紀錄；
// 照片回應只交給呼叫端元件顯示，不寫入 store、localStorage 或 log。
export const kycApi = {
  // params: { status: '' | 'pending' | 'approved' | 'rejected', limit, offset }；回 { list, total }
  list: (params) => server.get('/backend/kyc', { params }).then((r) => r.data.data),
  detail: (userId) => server.get(`/backend/kyc/${userId}`).then((r) => r.data.data),
  // side: 'front' | 'back'；回 { mime, base64 }
  photo: (userId, side) => server.get(`/backend/kyc/${userId}/photos/${side}`).then((r) => r.data.data),
  approve: (userId) => server.post(`/backend/kyc/${userId}/approve`),
  // reason 會顯示給使用者；審核人由後端取自登入 token
  reject: (userId, reason) => server.post(`/backend/kyc/${userId}/reject`, { reason }),
}
