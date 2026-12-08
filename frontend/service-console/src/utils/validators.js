export const isEmail = (value) => /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(value)
export const isTaxId = (value) => /^\d{8}$/.test(value)
export const isMobilePhone = (value) => /^09\d{8}$/.test(value)
// 與後端 service/backend_account 的帳號規則一致
export const isAdminUsername = (value) => /^[A-Za-z0-9._@-]{3,50}$/.test(value)
// 暫停下單原因：去除前後空白後 1-100 字（與後端 service/backend_admin 一致）
export const SUSPEND_REASON_MAX_LENGTH = 100
export const isSuspendReason = (value) => {
  const length = [...value.trim()].length
  return length > 0 && length <= SUSPEND_REASON_MAX_LENGTH
}
