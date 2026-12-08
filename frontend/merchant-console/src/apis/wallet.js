import server from './index'
import { fetchAll, unwrap } from './response'

export const walletApi = {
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
