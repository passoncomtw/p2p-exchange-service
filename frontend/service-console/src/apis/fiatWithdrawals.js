import server from './index'

// 後台法幣提領審核（超級管理員與財務）；審核人由後端取自登入 token
export const fiatWithdrawalsApi = {
  // params: { status: 'pending' | 'approved' | 'rejected' | 'all', limit, offset }；回 { list, total }
  list: (params) => server.get('/backend/fiat-withdrawals', { params }).then((r) => r.data.data),
  // 核可自鎖定餘額扣除，款項由線下匯款撥付
  approve: (id) => server.put(`/backend/fiat-withdrawals/${id}/review`, { action: 'approve' }),
  // 駁回將鎖定金額退回可用
  reject: (id, reason) => server.put(`/backend/fiat-withdrawals/${id}/review`, { action: 'reject', reason }),
}
