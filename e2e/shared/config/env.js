import { config } from 'dotenv'
import path from 'path'
import { fileURLToPath } from 'url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
config({ path: path.resolve(__dirname, '../../.env') })

const required = (key) => {
  const value = process.env[key]
  if (!value) throw new Error(`Missing required env var: ${key}`)
  return value
}

export const env = {
  apiUrl: required('E2E_API_URL'),
  webUrl: required('E2E_WEB_URL'),
  admin: {
    username: required('E2E_ADMIN_USERNAME'),
    password: required('E2E_ADMIN_PASSWORD'),
  },
  app: {
    username: required('E2E_APP_USERNAME'),
    password: required('E2E_APP_PASSWORD'),
  },
}
