// 以本次產生的測試資料執行單一 Maestro 流程（案例 4 使用）
// 用法：E2E_MOBILE_PLATFORM=ios node mobile/run.js flows/auth/register-login-logout.yaml
import { createAppPassword, createPhone, maskPhone } from '../shared/data.js'
import { runMaestroFlow, toMaestroPattern } from '../shared/maestro.js'

const flow = process.argv[2]
if (!flow) {
  console.error('請指定流程，例如 flows/auth/register-login-logout.yaml')
  process.exit(1)
}

const phone = createPhone()
const params = { PHONE: phone, PASSWORD: createAppPassword(), PHONE_MASKED: toMaestroPattern(maskPhone(phone)) }
console.log(`測試帳號：${phone}`)

try {
  const { output } = await runMaestroFlow(flow, params)
  console.log(output)
} catch (error) {
  console.error(error.message)
  process.exit(1)
}
