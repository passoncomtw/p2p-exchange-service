import { createBankAccount, createConsolePassword, createMerchant } from '../data.js'
import { generateTotp } from '../totp.js'
import { createAppUser, createOrder, passKyc } from './app.js'
import { createMerchantAccount, depositToMember } from './backoffice.js'
import { apiClient } from './client.js'

// 商戶 API：只用於建立前置資料與觸發放行

const LISTING_PRICE = '32.5'
export const STOCK_USDT = '100'
// STOCK_USDT × LISTING_PRICE
const STOCK_FIAT = '3250'
const MIN_ORDER_FIAT = '500'
const MAX_ORDER_FIAT = '5000'

/** 開通商戶並完成首次改密碼與二次驗證綁定；回傳 token 與登入所需資料（lastTotpStep 為已使用的驗證碼時間窗） */
export const activateMerchant = async (adminToken) => {
  const merchant = createMerchant()
  const password = createConsolePassword()
  const { temporaryPassword } = await createMerchantAccount(adminToken, merchant)
  const login = await apiClient.post('/merchant/auth/login', { email: merchant.loginEmail, password: temporaryPassword })
  const changed = await apiClient.put(
    '/merchant/me/password',
    { currentPassword: temporaryPassword, newPassword: password },
    login.token,
  )
  const { secret } = await apiClient.post('/merchant/me/totp', {}, changed.token)
  const { code, step } = await generateTotp(secret)
  const { token } = await apiClient.post('/merchant/me/totp/confirm', { code }, changed.token)
  await apiClient.post('/merchant/payment-methods', { type: 'bank_transfer', ...createBankAccount() }, token)
  return { name: merchant.name, email: merchant.loginEmail, password, token, totpSecret: secret, lastTotpStep: step }
}

const createListing = (token, { type, amount }) =>
  apiClient.post('/merchant/listings', {
    type,
    cryptoCurrency: 'USDT',
    fiatCurrency: 'TWD',
    totalAmount: amount,
    price: LISTING_PRICE,
    minOrderFiat: MIN_ORDER_FIAT,
    maxOrderFiat: MAX_ORDER_FIAT,
  }, token)

/** 手動入金只限一般會員；商戶的 USDT 改由會員賣給商戶的買幣掛單取得，每次增加 STOCK_USDT */
export const fundMerchant = async (adminToken, merchantToken) => {
  const { id: listingId } = await createListing(merchantToken, { type: 'buy', amount: STOCK_USDT })
  const seller = await createAppUser()
  await passKyc(adminToken, seller)
  await depositToMember(adminToken, seller.id, { amount: STOCK_USDT })
  const { id: orderId } = await createOrder(seller.token, { listingId, fiatAmount: STOCK_FIAT })
  await releaseOrder(merchantToken, orderId)
}

/** 建立有餘額的商戶與一張賣幣掛單，供 App 使用者購買 */
export const createSellListing = async (adminToken) => {
  const merchant = await activateMerchant(adminToken)
  await fundMerchant(adminToken, merchant.token)
  const { id } = await createListing(merchant.token, { type: 'sell', amount: STOCK_USDT })
  return { id, merchant }
}

export const releaseOrder = (token, orderId) => apiClient.put(`/merchant/orders/${orderId}/confirm`, {}, token)
