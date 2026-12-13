import server from './index'
import { fetchAll, unwrap } from './response'

export const walletApi = {
  wallets: () => server.get('/merchant/wallets').then(unwrap).then((data) => data.list ?? []),
  // 伺服端篩選與分頁：category（deposit、lock、release、receive、withdraw）、ref（單號前綴）；回 { list, total }
  ledgers: async ({ category, ref, limit, offset }) => {
    try {
      const params = { category: category || undefined, ref: ref || undefined, limit, offset }
      const data = unwrap(await server.get('/merchant/wallets/USDT/ledgers', { params }))
      return { list: data.list ?? [], total: data.total ?? 0 }
    } catch (error) {
      // 尚未建立錢包時後端回 404
      if (error.response?.status === 404) return { list: [], total: 0 }
      throw error
    }
  },
  depositInfo: () => server.get('/merchant/wallets/crypto/deposit-info').then(unwrap),
  deposits: () => fetchAll('/merchant/wallets/crypto/deposits'),
  withdrawals: () => fetchAll('/merchant/wallets/crypto/withdrawals'),
  // 目前的平台手續費、鏈上網路費與單筆最低數量；預估到帳 = 數量 - 手續費 - 網路費
  withdrawInfo: () => server.get('/merchant/wallets/crypto/withdraw-info').then(unwrap),
  // 金額為十進位字串；expectedFee、expectedNetworkFee 為畫面顯示的費用，與目前設定不同時後端回 409 且不建立提幣
  // totpCode 為 6 位數二次驗證碼，缺漏或錯誤時後端回 400
  withdraw: ({ toAddress, amount, expectedFee, expectedNetworkFee, totpCode }) =>
    server.post('/merchant/wallets/crypto/withdraw', { toAddress, amount, expectedFee, expectedNetworkFee, totpCode }).then(unwrap),
}
