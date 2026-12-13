import server from './index'

// 平台熱錢包與綠界設定（唯讀，錢包權限）；任一來源查詢失敗時該餘額為 "0"
export const platformApi = {
  // 回 { tron: { enabled, network, hotWalletAddress, usdtContractAddress, confirmationBlocks, onChainBalance, platformVirtualBalance }, ecpay: { enabled, merchantId, baseUrl } }
  walletInfo: () => server.get('/backend/platform/wallet-info').then((r) => r.data.data),
}
