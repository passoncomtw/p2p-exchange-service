import server from './index'

// 後台充值列表（唯讀，超級管理員與財務）
export const depositsApi = {
  // params: { status: 'pending' | 'confirmed' | 'failed' | 'all', limit, offset }；回 { list, total }
  listCrypto: (params) => server.get('/backend/crypto-deposits', { params }).then((r) => r.data.data),
  // params: { status: 'waiting_payment' | 'awaiting_result' | 'credited' | 'incomplete' | 'cancelled' | 'all', limit, offset }；回 { list, total }
  listFiat: (params) => server.get('/backend/fiat-deposits', { params }).then((r) => r.data.data),
  cancelFiat: (id) => server.delete(`/backend/fiat-deposits/${id}`),
}
