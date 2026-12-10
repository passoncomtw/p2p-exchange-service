import server from './index'

const unwrap = (response) => response.data.data

// 僅超級管理員可用。開通回應含一次性臨時密碼，畫面不讀取也不保存（依設計稿改由寄信通知）。
export const merchantsApi = {
  // params：{ status, limit, offset }；回 { list, total }
  list: (params) => server.get('/backend/merchants', { params }).then(unwrap),
  // 回基本資料、stats 與最近充值、下發紀錄
  detail: (id) => server.get(`/backend/merchants/${id}`).then(unwrap),
  create: ({ name, legalEntity, taxId, contactName, contactPhone, loginEmail }) =>
    server.post('/backend/merchants', { name, legalEntity, taxId, contactName, contactPhone, loginEmail }).then(unwrap),
  suspend: (id) => server.post(`/backend/merchants/${id}/suspend`),
  resume: (id) => server.post(`/backend/merchants/${id}/resume`),
}
