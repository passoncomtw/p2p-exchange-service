// 與後端 service/backend_auth/password.go 的規則一致（兩個後台共用同一套）；後端另會拒絕系統預設密碼
// findPasswordFormError 回傳 i18n key 的最後一段，無錯誤時回傳 null
export const PASSWORD_MIN_LENGTH = 8
export const PASSWORD_MAX_BYTES = 72

const characterCount = (value) => [...value].length
const byteLength = (value) => new TextEncoder().encode(value).length

export const findPasswordFormError = ({ current, next, confirm }) => {
  if (!current) return 'currentRequired'
  if (characterCount(next) < PASSWORD_MIN_LENGTH) return 'tooShort'
  if (byteLength(next) > PASSWORD_MAX_BYTES) return 'tooLong'
  if (next === current) return 'unchanged'
  if (next !== confirm) return 'mismatch'
  return null
}
