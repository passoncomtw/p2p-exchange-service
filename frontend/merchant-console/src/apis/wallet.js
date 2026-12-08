import server from './index'
import { fetchAll, unwrap } from './response'

export const walletApi = {
  wallets: () => server.get('/merchant/wallets').then(unwrap).then((data) => data.list ?? []),
  ledgers: async () => {
    try {
      return await fetchAll('/merchant/wallets/USDT/ledgers')
    } catch (error) {
      // 尚未建立錢包時後端回 404
      if (error.response?.status === 404) return []
      throw error
    }
  },
  depositInfo: () => server.get('/merchant/wallets/crypto/deposit-info').then(unwrap),
  deposits: () => fetchAll('/merchant/wallets/crypto/deposits'),
  withdrawals: () => fetchAll('/merchant/wallets/crypto/withdrawals'),
  // 金額為十進位字串；totpCode 為 6 位數二次驗證碼，缺漏或錯誤時後端回 400
  withdraw: ({ toAddress, amount, totpCode }) =>
    server.post('/merchant/wallets/crypto/withdraw', { toAddress, amount, totpCode }).then(unwrap),
}
