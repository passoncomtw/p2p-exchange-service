import server from './index'

// 後台下發（USDT 提幣）審核；審核人由後端取自登入 token
export const cryptoWithdrawalsApi = {
  // params: { tab: 'pending_review' | 'auto' | 'processed' | 'all', limit, offset }；回 { list, total }
  list: (params) => server.get('/backend/crypto-withdrawals', { params }).then((r) => r.data.data),
  approve: (id) => server.post(`/backend/crypto-withdrawals/${id}/approve`),
  // reason 會顯示給使用者
  reject: (id, reason) => server.post(`/backend/crypto-withdrawals/${id}/reject`, { reason }),
}
