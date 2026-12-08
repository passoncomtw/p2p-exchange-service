import { createSlice } from '@reduxjs/toolkit'

// role 與 mustChangePassword 只用於畫面顯示與導頁；實際授權以後端每次請求查 DB 為準
const SIGNED_OUT = {
  isAuth: false,
  token: null,
  username: null,
  adminId: null,
  name: null,
  role: null,
  mustChangePassword: false,
  error: null,
}

const authSlice = createSlice({
  name: 'auth',
  initialState: SIGNED_OUT,
  reducers: {
    signIn: () => {},         // saga trigger
    loadProfile: () => {},    // saga trigger
    signInSuccess: (state, { payload }) => {
      Object.assign(state, SIGNED_OUT, {
        isAuth: true,
        token: payload.token,
        username: payload.username,
        mustChangePassword: Boolean(payload.mustChangePassword),
      })
      localStorage.setItem('token', payload.token)
    },
    signInError: (state, { payload }) => {
      Object.assign(state, SIGNED_OUT, { error: payload })
      localStorage.removeItem('token')
    },
    signOut: (state) => {
      Object.assign(state, SIGNED_OUT)
      localStorage.removeItem('token')
    },
    profileLoaded: (state, { payload }) => {
      state.adminId = payload.id
      state.username = payload.username
      state.name = payload.name
      state.role = payload.role
      state.mustChangePassword = Boolean(payload.mustChangePassword)
    },
    // 改密碼成功：後端已撤銷舊 token，改用回應中的新 token
    passwordChanged: (state, { payload }) => {
      state.token = payload.token
      state.mustChangePassword = false
      localStorage.setItem('token', payload.token)
    },
    // 後端以 403 code 40301 表示須先改密碼
    passwordChangeRequired: (state) => {
      state.mustChangePassword = true
    },
  },
})

export const {
  signIn, loadProfile, signInSuccess, signInError, signOut, profileLoaded, passwordChanged, passwordChangeRequired,
} = authSlice.actions

// isAuth 為 true 但 token 為空時視為未登入，避免登入頁與受保護路由互相重導
export const selectIsAuthenticated = (state) => Boolean(state.auth.isAuth && state.auth.token)

export default authSlice.reducer
