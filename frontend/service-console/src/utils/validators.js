export const isEmail = (value) => /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(value)
export const isTaxId = (value) => /^\d{8}$/.test(value)
export const isMobilePhone = (value) => /^09\d{8}$/.test(value)
// 與後端 service/backend_account 的帳號規則一致
export const isAdminUsername = (value) => /^[A-Za-z0-9._@-]{3,50}$/.test(value)
