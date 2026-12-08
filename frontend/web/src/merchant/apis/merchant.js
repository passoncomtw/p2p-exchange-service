import server from './client'

// 後端提領、充值紀錄的單頁上限為 100，超過會退回 20
const PAGE_LIMIT = 100

const unwrap = (response) => response.data.data

// 後端列表不支援本後台需要的篩選與總數，逐頁取完後在前端處理
const fetchAll = async (url, params) => {
  const rows = []
  for (let offset = 0; ; offset += PAGE_LIMIT) {
    const { list } = unwrap(await server.get(url, { params: { ...params, limit: PAGE_LIMIT, offset } }))
    rows.push(...(list ?? []))
    if ((list?.length ?? 0) < PAGE_LIMIT) return rows
  }
}

export const merchantApi = {
  login: (payload) => server.post('/app/auth/login', payload).then(unwrap),
  orders: () => fetchAll('/app/orders', { role: 'seller' }),
  confirmOrder: (id) => server.put(`/app/orders/${id}/confirm`).then(unwrap),
  listings: () => fetchAll('/app/listings/mine', { type: 'sell' }),
  createListing: (payload) => server.post('/app/listings', payload).then(unwrap),
  cancelListing: (id) => server.put(`/app/listings/${id}/cancel`).then(unwrap),
  paymentMethods: () => server.get('/app/payment-methods').then(unwrap).then((data) => data.list ?? []),
  wallets: () => server.get('/app/wallets').then(unwrap).then((data) => data.list ?? []),
  ledgers: async () => {
    try {
      return await fetchAll('/app/wallets/USDT/ledgers')
    } catch (error) {
      // 尚未建立錢包時後端回 404
      if (error.response?.status === 404) return []
      throw error
    }
  },
  depositInfo: () => server.get('/app/wallets/crypto/deposit-info').then(unwrap),
  deposits: () => fetchAll('/app/wallets/crypto/deposits'),
  withdrawals: () => fetchAll('/app/wallets/crypto/withdrawals'),
  withdraw: (payload) => server.post('/app/wallets/crypto/withdraw', payload).then(unwrap),
}
