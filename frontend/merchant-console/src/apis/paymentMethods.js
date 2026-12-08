import server from './index'
import { unwrap } from './response'

export const paymentMethodsApi = {
  list: () => server.get('/app/payment-methods').then(unwrap).then((data) => data.list ?? []),
}
