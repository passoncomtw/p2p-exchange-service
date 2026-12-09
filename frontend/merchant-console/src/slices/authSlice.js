import { createSlice } from '@reduxjs/toolkit'

export const TOKEN_KEY = 'merchant-token'
export const MERCHANT_STATUS_ACTIVE = 'active'

// status、mustChangePassword、totpBound 只用於導頁與顯示；實際授權以後端每次請求查 DB 為準。
// 二次驗證秘密與密碼一律不放進 store（store 的 auth 會被保存到 localStorage）。
const SIGNED_OUT = {
  isAuth: false,
  token: null,
  email: null,
  merchantId: null,
  name: null,
  status: null,
  mustChangePassword: false,
  totpBound: false,
  submitting: false,
  totpRequired: false,
}

const applyProgress = (state, { status, mustChangePassword, totpBound }) => {
  state.status = status
  state.mustChangePassword = Boolean(mustChangePassword)
  state.totpBound = Boolean(totpBound)
}

const authSlice = createSlice({
  name: 'auth',
  initialState: SIGNED_OUT,
  reducers: {
    signIn: (state) => {
      state.submitting = true
    },
    loadProfile: () => {}, // saga trigger
    // payload：登入回應（token 與設定進度）加上登入 Email
    signInSuccess: (state, { payload }) => {
      Object.assign(state, SIGNED_OUT, { isAuth: true, token: payload.token, email: payload.email })
      applyProgress(state, payload)
      localStorage.setItem(TOKEN_KEY, payload.token)
    },
    // totpRequired：密碼正確但須輸入二次驗證碼
    signInError: (state, { payload }) => {
      Object.assign(state, SIGNED_OUT, { totpRequired: Boolean(payload?.totpRequired) })
      localStorage.removeItem(TOKEN_KEY)
    },
    signOut: (state) => {
      Object.assign(state, SIGNED_OUT)
      localStorage.removeItem(TOKEN_KEY)
    },
    profileLoaded: (state, { payload }) => {
      state.merchantId = payload.id
      state.name = payload.name
      state.email = payload.loginEmail
      applyProgress(state, payload)
    },
    // 改密碼或完成二次驗證綁定後，後端已撤銷舊 token，改用回應中的新 token
    tokenRenewed: (state, { payload }) => {
      state.token = payload.token
      applyProgress(state, payload)
      localStorage.setItem(TOKEN_KEY, payload.token)
    },
    // 後端以 403 code 40302 表示須先完成首次設定；實際進度由 GET /merchant/me 重新取得
    setupRequired: (state) => {
      if (state.status === MERCHANT_STATUS_ACTIVE) state.status = 'pending'
    },
  },
})

export const {
  signIn, loadProfile, signInSuccess, signInError, signOut, profileLoaded, tokenRenewed, setupRequired,
} = authSlice.actions

// isAuth 為 true 但 token 為空時視為未登入，避免登入頁與受保護路由互相重導
export const selectIsAuthenticated = (state) => Boolean(state.auth.isAuth && state.auth.token)

// 尚未取得狀態時回 null，由呼叫端顯示載入中
export const selectNeedsSetup = ({ auth }) => {
  if (!auth.status) return null
  return auth.status !== MERCHANT_STATUS_ACTIVE || auth.mustChangePassword || !auth.totpBound
}

export default authSlice.reducer
