import { createSlice } from '@reduxjs/toolkit'

const authSlice = createSlice({
  name: 'auth',
  initialState: {
    isAuth: false,
    token: null,
    username: null,
    error: null,
  },
  reducers: {
    signIn: () => {},         // saga trigger
    signInSuccess: (state, { payload }) => {
      state.isAuth = true
      state.token = payload.token
      state.username = payload.username
      state.error = null
      localStorage.setItem('token', payload.token)
    },
    signInError: (state, { payload }) => {
      state.isAuth = false
      state.token = null
      state.error = payload
      localStorage.removeItem('token')
    },
    signOut: (state) => {
      state.isAuth = false
      state.token = null
      state.username = null
      state.error = null
      localStorage.removeItem('token')
    },
  },
})

export const { signIn, signInSuccess, signInError, signOut } = authSlice.actions

// isAuth 為 true 但 token 為空時視為未登入，避免登入頁與受保護路由互相重導
export const selectIsAuthenticated = (state) => Boolean(state.auth.isAuth && state.auth.token)

export default authSlice.reducer
