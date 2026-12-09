import server from './index'
import { unwrap } from './response'

// 目前後端只支援銀行轉帳
export const PAYMENT_METHOD_TYPE = 'bank_transfer'

export const paymentMethodsApi = {
  list: () => server.get('/merchant/payment-methods').then(unwrap).then((data) => data.list ?? []),
  create: ({ bankName, accountName, accountNumber }) =>
    server.post('/merchant/payment-methods', { type: PAYMENT_METHOD_TYPE, bankName, accountName, accountNumber }).then(unwrap),
}
