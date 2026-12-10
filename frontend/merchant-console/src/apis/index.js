import { createApiClient } from 'console-web/apis/createApiClient'
import { TOKEN_KEY } from 'src/slices/authSlice'

const HTTP_UNAUTHORIZED = 401
const HTTP_FORBIDDEN = 403
// 後端以 403 + 此 code 表示商家帳號尚未啟用
export const SETUP_REQUIRED_CODE = 40302

// 由 store 註冊，避免本模組 import store 造成循環依賴
let setupRequiredHandler = null

export const setSetupRequiredHandler = (handler) => {
  setupRequiredHandler = handler
}

export const isSetupRequired = (error) =>
  error?.response?.status === HTTP_FORBIDDEN && error.response.data?.code === SETUP_REQUIRED_CODE

const { server, setUnauthorizedHandler, isLoginRequest } = createApiClient({
  readToken: () => localStorage.getItem(TOKEN_KEY) || null,
  loginPath: '/merchant/auth/login',
  onForbidden: (error) => {
    if (isSetupRequired(error)) setupRequiredHandler?.(error)
  },
})

// 401（登出）與 403 code 40302（登出）由攔截器統一處理，畫面不需重複提示
export const isHandledGlobally = (error) =>
  (error?.response?.status === HTTP_UNAUTHORIZED && !isLoginRequest(error.config?.url)) || isSetupRequired(error)

export const apiErrorMessage = (error, fallback) => error?.response?.data?.message || fallback

export { setUnauthorizedHandler }
export default server
