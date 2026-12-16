import { config } from 'dotenv'
import path from 'path'
import { fileURLToPath } from 'url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
config({ path: path.resolve(__dirname, '../../.env'), quiet: true })

const required = (key) => {
  const value = process.env[key]
  if (!value) throw new Error(`Missing required env var: ${key}（請參考 e2e/.env.example）`)
  return value
}

const MOBILE_PLATFORMS = ['ios', 'android']

const mobilePlatform = () => {
  const value = process.env.E2E_MOBILE_PLATFORM?.trim().toLowerCase()
  if (!value) return null
  if (!MOBILE_PLATFORMS.includes(value)) throw new Error(`E2E_MOBILE_PLATFORM 只能是 ${MOBILE_PLATFORMS.join(' 或 ')}`)
  return value
}

export const env = {
  apiUrl: required('E2E_API_URL'),
  serviceConsoleUrl: required('E2E_SERVICE_CONSOLE_URL'),
  merchantConsoleUrl: required('E2E_MERCHANT_CONSOLE_URL'),
  admin: {
    username: required('E2E_ADMIN_USERNAME'),
    password: required('E2E_ADMIN_PASSWORD'),
  },
  mobile: {
    platform: mobilePlatform(),
    device: process.env.E2E_MAESTRO_DEVICE || null,
  },
}
