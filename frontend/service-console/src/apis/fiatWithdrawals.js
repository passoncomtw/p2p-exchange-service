import server from './index'

// 法幣提領審核；審核人由後端取自登入 token
export const fiatWithdrawalsApi = {
  // params: { status: 'pending' | 'approved' | 'rejected' | 'all', limit, offset }；回 { list, total }
  list: (params) => server.get('/backend/fiat-withdrawals', { params }).then((r) => r.data.data),
  approve: (id) => server.put(`/backend/fiat-withdrawals/${id}/review`, { action: 'approve' }),
  // reason 會顯示給使用者
  reject: (id, reason) => server.put(`/backend/fiat-withdrawals/${id}/review`, { action: 'reject', reason }),
}
