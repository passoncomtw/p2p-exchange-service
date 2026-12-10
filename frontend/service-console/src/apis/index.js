import { createApiClient } from 'console-web/apis/createApiClient'

// 後端以 403 + 此 code 表示帳號須先修改密碼
export const PASSWORD_CHANGE_REQUIRED_CODE = 40301

// 由 store 註冊，避免本模組 import store 造成循環依賴
let forbiddenHandler = null

export const setForbiddenHandler = (handler) => {
  forbiddenHandler = handler
}

const { server, setUnauthorizedHandler } = createApiClient({
  readToken: () => localStorage.getItem('token') || null,
  loginPath: '/backend/auth/login',
  onForbidden: (error) =>
    forbiddenHandler?.({ passwordChangeRequired: error.response.data?.code === PASSWORD_CHANGE_REQUIRED_CODE }),
})

export { setUnauthorizedHandler }
export default server
