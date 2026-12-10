import server from 'src/apis/index'
import { unwrap } from 'src/apis/response'

// 商家專用登入；code 為 6 位數二次驗證碼
export const loginApi = ({ email, password, code }) =>
  server.post('/merchant/auth/login', { email, password, code }).then(unwrap)

export const meApi = {
  profile: () => server.get('/merchant/me').then(unwrap),
}
