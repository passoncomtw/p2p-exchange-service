import server from 'src/apis/index'
import { unwrap } from 'src/apis/response'

// 商家專用登入；code 為 6 位數二次驗證碼，尚未綁定時省略
export const loginApi = ({ email, password, code }) =>
  server.post('/merchant/auth/login', code ? { email, password, code } : { email, password }).then(unwrap)

// 待啟用（尚未完成首次設定）的商家也可呼叫以下 API
export const meApi = {
  profile: () => server.get('/merchant/me').then(unwrap),
  // 成功後舊 token 失效，回傳新 token 與設定進度
  changePassword: ({ currentPassword, newPassword }) =>
    server.put('/merchant/me/password', { currentPassword, newPassword }).then(unwrap),
  // 回傳 { secret, otpauthUri }，只出現這一次；尚未確認前再次呼叫會換成新的秘密
  setupTotp: () => server.post('/merchant/me/totp').then(unwrap),
  // 成功後舊 token 失效，回傳新 token 與設定進度
  confirmTotp: (code) => server.post('/merchant/me/totp/confirm', { code }).then(unwrap),
}
