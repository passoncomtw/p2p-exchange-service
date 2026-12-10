import axios from 'axios'
import { requestTracker } from 'console-web/apis/requestTracker'

const REQUEST_TIMEOUT_MS = 30_000
const HTTP_UNAUTHORIZED = 401
const HTTP_FORBIDDEN = 403

const runHandler = (handler, ...args) => {
  try {
    handler(...args)
  } catch (handlerError) {
    // handler 失敗不可吞掉原始錯誤，呼叫端仍需收到 reject
    console.error(handlerError)
  }
}

export const createApiClient = ({ readToken, loginPath, onForbidden }) => {
  // 由 store 註冊，避免 API 模組 import store 造成循環依賴
  let unauthorizedHandler = null

  const setUnauthorizedHandler = (handler) => {
    unauthorizedHandler = handler
  }

  const isLoginRequest = (url = '') => url.split('?')[0].replace(/\/+$/, '').endsWith(loginPath)

  // 只有「目前這組 token」被後端拒絕才視為登入失效；
  // 登入失敗、或 token 已在請求送出後被更換（例如重新登入、改密碼換發），都不觸發登出
  const shouldHandleUnauthorized = (error) => {
    const { config, response } = error
    if (!config || response?.status !== HTTP_UNAUTHORIZED) return false
    if (isLoginRequest(config.url)) return false
    return (config.sentToken ?? null) === readToken()
  }

  const server = axios.create({
    baseURL: import.meta.env.VITE_API_URL,
    timeout: REQUEST_TIMEOUT_MS,
    headers: { 'Content-Type': 'application/json' },
  })

  server.interceptors.request.use((config) => {
    config.requestId = crypto.randomUUID()
    // silent：背景請求（例如輪詢）不顯示全畫面 loading
    if (!config.silent) requestTracker.start(config.requestId)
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
      if (error.response?.status === HTTP_FORBIDDEN) runHandler(onForbidden, error)
      return Promise.reject(error)
    },
  )

  return { server, setUnauthorizedHandler, isLoginRequest }
}
