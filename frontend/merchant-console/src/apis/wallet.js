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
  // 目前的平台手續費與單筆最低數量（含手續費）；預估到帳 = 數量 - 手續費
  withdrawInfo: () => server.get('/merchant/wallets/crypto/withdraw-info').then(unwrap),
  // 金額為十進位字串；totpCode 為 6 位數二次驗證碼，缺漏或錯誤時後端回 400；
  // expectedFee 為畫面顯示的手續費，與目前設定不同時後端回 409 且不建立提幣
  withdraw: ({ toAddress, amount, expectedFee, totpCode }) =>
    server.post('/merchant/wallets/crypto/withdraw', { toAddress, amount, expectedFee, totpCode }).then(unwrap),
}
