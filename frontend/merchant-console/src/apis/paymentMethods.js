import server from './index'
import { unwrap } from './response'

// 目前後端只支援銀行轉帳
export const PAYMENT_METHOD_TYPE = 'bank_transfer'

export const paymentMethodsApi = {
  list: () => server.get('/merchant/payment-methods').then(unwrap).then((data) => data.list ?? []),
  create: ({ bankName, accountName, accountNumber }) =>
    server.post('/merchant/payment-methods', { type: PAYMENT_METHOD_TYPE, bankName, accountName, accountNumber }).then(unwrap),
  // 以新帳戶取代啟用中的收款方式 id；totpCode 缺漏或錯誤時後端回 400。
  // 回 { id, activeOrderCount }：activeOrderCount 為仍使用原帳戶的進行中訂單筆數
  change: (id, { bankName, accountName, accountNumber, totpCode }) =>
    server.put(`/merchant/payment-methods/${id}`, { bankName, accountName, accountNumber, totpCode }).then(unwrap),
}
