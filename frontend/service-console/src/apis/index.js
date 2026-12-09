import axios from 'axios'
import { requestTracker } from 'src/apis/requestTracker'

const REQUEST_TIMEOUT_MS = 30_000
const HTTP_UNAUTHORIZED = 401
const HTTP_FORBIDDEN = 403
const LOGIN_PATH = '/backend/auth/login'
// 後端以 403 + 此 code 表示帳號須先修改密碼
export const PASSWORD_CHANGE_REQUIRED_CODE = 40301

// 由 store 註冊，避免本模組 import store 造成循環依賴
let unauthorizedHandler = null
let forbiddenHandler = null

export const setUnauthorizedHandler = (handler) => {
  unauthorizedHandler = handler
}

export const setForbiddenHandler = (handler) => {
  forbiddenHandler = handler
}

const readToken = () => localStorage.getItem('token') || null

const isLoginRequest = (url = '') => url.split('?')[0].replace(/\/+$/, '').endsWith(LOGIN_PATH)

// 只有「目前這組 token」被後端拒絕才視為登入逾時；
// 登入失敗、或 token 已在請求送出後被更換（例如重新登入），都不觸發登出
const shouldHandleUnauthorized = (error) => {
  const { config, response } = error
  if (!config || response?.status !== HTTP_UNAUTHORIZED) return false
  if (isLoginRequest(config.url)) return false
  return (config.sentToken ?? null) === readToken()
}

const isPasswordChangeRequired = (error) => error.response?.data?.code === PASSWORD_CHANGE_REQUIRED_CODE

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
  headers: {
    'Content-Type': 'application/json',
  },
})

server.interceptors.request.use((config) => {
  config.requestId = crypto.randomUUID()
  requestTracker.start(config.requestId)
  const token = readToken()
  config.sentToken = token
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

server.interceptors.response.use(
  (response) => {
    requestTracker.finish(response.config.requestId)
    return response
  },
  (error) => {
    requestTracker.finish(error.config?.requestId)
    if (unauthorizedHandler && shouldHandleUnauthorized(error)) {
      runHandler(unauthorizedHandler, error)
    }
    if (forbiddenHandler && error.response?.status === HTTP_FORBIDDEN) {
      runHandler(forbiddenHandler, { passwordChangeRequired: isPasswordChangeRequired(error) })
    }
    return Promise.reject(error)
  },
)

export default server
