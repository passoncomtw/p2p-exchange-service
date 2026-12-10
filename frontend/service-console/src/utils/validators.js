export const isEmail = (value) => /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(value)
export const isTaxId = (value) => /^\d{8}$/.test(value)
// 與後端 service/backend_account 的帳號規則一致
export const isAdminUsername = (value) => /^[A-Za-z0-9._@-]{3,50}$/.test(value)
// 暫停下單原因：去除前後空白後 1-100 字（與後端 service/backend_admin 一致）
export const SUSPEND_REASON_MAX_LENGTH = 100
export const isSuspendReason = (value) => {
  const length = [...value.trim()].length
  return length > 0 && length <= SUSPEND_REASON_MAX_LENGTH
}

// 訂單強制取消原因：規則同為去除前後空白後 1-100 字（與後端 service/backend_order 一致）
export const ORDER_CANCEL_REASON_MAX_LENGTH = 100
export const isOrderCancelReason = (value) => {
  const length = [...value.trim()].length
  return length > 0 && length <= ORDER_CANCEL_REASON_MAX_LENGTH
}

// 系統設定：範圍與後端 service/system_setting 一致（後端仍會再驗證）
export const SETTINGS_RULES = {
  paymentTimeLimitMinutes: { kind: 'integer', min: 5, max: 60 },
  releaseTimeoutMinutes: { kind: 'integer', min: 5, max: 60 },
  orderMinFiat: { kind: 'amount', min: 1, max: 100000000 },
  orderMaxFiat: { kind: 'amount', min: 1, max: 100000000, atLeast: 'orderMinFiat' },
  maxActiveOrders: { kind: 'integer', min: 1, max: 100 },
  maxDailyCancellations: { kind: 'integer', min: 1, max: 100 },
  withdrawFee: { kind: 'amount', min: 0, max: 100000000 },
  withdrawAutoApproveThreshold: { kind: 'amount', min: 0, max: 100000000 },
  cardDepositMinFiat: { kind: 'amount', min: 1, max: 100000000 },
  cardDepositMaxFiat: { kind: 'amount', min: 1, max: 100000000, atLeast: 'cardDepositMinFiat' },
}

// 匯率來源：與後端 pkg/exchangerate.Sources 一致
export const RATE_SOURCES = ['binance_currency', 'binance_fiat_price']

const INTEGER_PATTERN = /^\d+$/
// 金額：非負十進位，小數最多 4 位
const AMOUNT_PATTERN = /^\d+(\.\d{1,4})?$/

// 回傳 { 欄位: { rule, min, max } }，沒有錯誤時為空物件；rule 為 required | integer | amount | range | atLeast
export const validateSettings = (values) => {
  const errors = {}
  if (!RATE_SOURCES.includes(values.rateSource)) errors.rateSource = { rule: 'required' }
  Object.entries(SETTINGS_RULES).forEach(([field, rule]) => {
    const raw = String(values[field] ?? '').trim()
    if (raw === '') {
      errors[field] = { rule: 'required' }
      return
    }
    const pattern = rule.kind === 'integer' ? INTEGER_PATTERN : AMOUNT_PATTERN
    if (!pattern.test(raw)) {
      errors[field] = { rule: rule.kind }
      return
    }
    const value = Number(raw)
    if (value < rule.min || value > rule.max) {
      errors[field] = { rule: 'range', min: rule.min, max: rule.max }
      return
    }
    if (rule.atLeast && !errors[rule.atLeast] && value < Number(values[rule.atLeast])) {
      errors[field] = { rule: 'atLeast' }
    }
  })
  return errors
}

// 送出前轉為 API 格式：次數與分鐘為整數，金額維持十進位字串，匯率來源原樣送出
export const toSettingsPayload = (values) => ({
  ...Object.fromEntries(Object.entries(SETTINGS_RULES).map(([field, rule]) => {
    const raw = String(values[field]).trim()
    return [field, rule.kind === 'integer' ? Number(raw) : raw]
  })),
  rateSource: values.rateSource,
})

// 商家開通：與後端 service/merchant_admin 的規則一致（後端仍會再驗證）
export const MERCHANT_FIELD_MAX_LENGTH = { name: 100, legalEntity: 100, contactName: 50 }
const CONTACT_PHONE_MAX_LENGTH = 30
export const isContactPhone = (value) => value.length <= CONTACT_PHONE_MAX_LENGTH && /^\+?[0-9][0-9 -]{5,29}$/.test(value)

// 手動入金金額：正數，最多 6 位小數（後端另驗證為正數）
export const MANUAL_DEPOSIT_DECIMALS = 6
export const isManualDepositAmount = (value) =>
  new RegExp(`^\\d+(\\.\\d{1,${MANUAL_DEPOSIT_DECIMALS}})?$`).test(value) && Number(value) > 0
