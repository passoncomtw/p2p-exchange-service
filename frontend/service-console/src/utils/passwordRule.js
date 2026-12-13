import { findPasswordFormError } from 'console-web/utils/password'

// 設計稿要求的新密碼強度，比後端（至少 8 碼）嚴格
const STRONG_PASSWORD = /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d).{10,}$/

// 回傳 i18n key 的最後一段，無錯誤時回傳 null
export const findPasswordError = (form) => {
  if (!form.current) return 'currentRequired'
  if (!STRONG_PASSWORD.test(form.next)) return 'weak'
  return findPasswordFormError(form)
}
