// 二次驗證碼：6 位數字（與後端 merchant_auth 一致）
export const isTotpCode = (value) => /^\d{6}$/.test(value)
