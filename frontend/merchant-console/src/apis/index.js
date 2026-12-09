import axios from 'axios'
import { requestTracker } from 'src/apis/requestTracker'
import { TOKEN_KEY } from 'src/slices/authSlice'

const REQUEST_TIMEOUT_MS = 30_000
const HTTP_UNAUTHORIZED = 401
const HTTP_FORBIDDEN = 403
const LOGIN_PATH = '/merchant/auth/login'
// 後端以 403 + 此 code 表示商家尚未完成首次設定（改密碼、綁定二次驗證）
export const SETUP_REQUIRED_CODE = 40302
// 登入時密碼正確但未帶二次驗證碼，後端回 401 + 此 code
export const TOTP_REQUIRED_CODE = 40111

// 由 store 註冊，避免本模組 import store 造成循環依賴
let unauthorizedHandler = null
let setupRequiredHandler = null

export const setUnauthorizedHandler = (handler) => {
  unauthorizedHandler = handler
}

export const setSetupRequiredHandler = (handler) => {
  setupRequiredHandler = handler
}

const readToken = () => localStorage.getItem(TOKEN_KEY) || null

const isLoginRequest = (url = '') => url.split('?')[0].replace(/\/+$/, '').endsWith(LOGIN_PATH)

// 只有「目前這組 token」被後端拒絕才視為登入失效（含停權）；
// 登入失敗、或 token 已在請求送出後被更換（例如改密碼後換發），都不觸發登出
const shouldHandleUnauthorized = (error) => {
  const { config, response } = error
  if (!config || response?.status !== HTTP_UNAUTHORIZED) return false
  if (isLoginRequest(config.url)) return false
  return (config.sentToken ?? null) === readToken()
}

export const isSetupRequired = (error) =>
  error?.response?.status === HTTP_FORBIDDEN && error.response.data?.code === SETUP_REQUIRED_CODE

// 401（登出）與 403 code 40302（導向首次設定）由攔截器統一處理，畫面不需重複提示
export const isHandledGlobally = (error) =>
  (error?.response?.status === HTTP_UNAUTHORIZED && !isLoginRequest(error.config?.url)) || isSetupRequired(error)

export const apiErrorMessage = (error, fallback) => error?.response?.data?.message || fallback

const runHandler = (handler, ...args) => {
  try {
    handler(...args)
  } catch (handlerError) {
    // handler 失敗不可吞掉原始錯誤，呼叫端仍需收到 reject
    console.error(handlerError)
  }
}

const server = axios.create({
  baseURL: import.meta.env.VITE_API_URL,
  timeout: REQUEST_TIMEOUT_MS,
  headers: { 'Content-Type': 'application/json' },
})

server.interceptors.request.use((config) => {
  config.requestId = crypto.randomUUID()
  requestTracker.start(config.requestId)
  const token = readToken()
  config.sentToken = token
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

server.interceptors.response.use(
  (response) => {
    requestTracker.finish(response.config.requestId)
    return response
  },
  (error) => {
    requestTracker.finish(error.config?.requestId)
    if (unauthorizedHandler && shouldHandleUnauthorized(error)) runHandler(unauthorizedHandler, error)
    if (setupRequiredHandler && isSetupRequired(error)) runHandler(setupRequiredHandler, error)
    return Promise.reject(error)
  },
)

export default server
