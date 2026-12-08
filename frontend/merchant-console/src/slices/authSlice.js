import { createSlice } from '@reduxjs/toolkit'

export const TOKEN_KEY = 'merchant-token'

const signedOut = { isAuth: false, token: null, username: null, submitting: false }

const authSlice = createSlice({
  name: 'auth',
  initialState: signedOut,
  reducers: {
    signIn: (state) => {
      state.submitting = true
    },
    signInSuccess: (state, { payload }) => {
      localStorage.setItem(TOKEN_KEY, payload.token)
      return { ...signedOut, isAuth: true, token: payload.token, username: payload.username }
    },
    signInError: () => signedOut,
    signOut: () => {
      localStorage.removeItem(TOKEN_KEY)
      return signedOut
    },
  },
})

export const { signIn, signInSuccess, signInError, signOut } = authSlice.actions
export default authSlice.reducer
