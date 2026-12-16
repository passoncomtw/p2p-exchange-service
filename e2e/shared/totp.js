import { authenticator } from 'otplib'

// 與後端 service/merchant_auth/totp.go 相同：30 秒一個時間窗，6 位數
const PERIOD_MS = 30_000
// 剩餘時間少於此值就等下一個時間窗，避免送出途中換碼
const MIN_REMAINING_MS = 5_000

authenticator.options = { step: PERIOD_MS / 1000, digits: 6 }

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))
const currentStep = () => Math.floor(Date.now() / PERIOD_MS)
const remainingMs = () => PERIOD_MS - (Date.now() % PERIOD_MS)

/**
 * 產生可安全送出的驗證碼。
 * 後端有防重放：同一個時間窗的驗證碼只能使用一次，所以傳入上次使用的 step 時，
 * 會等到下一個時間窗才產生新的驗證碼。
 * 回傳 { code, step }，step 供下一次呼叫使用。
 */
export const generateTotp = async (secret, { lastUsedStep } = {}) => {
  if (lastUsedStep !== undefined && currentStep() <= lastUsedStep) {
    await sleep(remainingMs() + 200)
  }
  if (remainingMs() < MIN_REMAINING_MS) {
    await sleep(remainingMs() + 200)
  }
  return { code: authenticator.generate(secret), step: currentStep() }
}

// 產生一個保證錯誤的驗證碼
export const wrongTotp = (secret) => {
  const valid = authenticator.generate(secret)
  return String((Number(valid) + 500_000) % 1_000_000).padStart(6, '0')
}
