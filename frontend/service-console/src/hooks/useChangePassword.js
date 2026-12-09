import { useCallback } from 'react'
import { useDispatch } from 'react-redux'
import { meApi } from 'src/apis/me'
import { passwordChanged } from 'src/slices/authSlice'

// 送出改密碼並改用後端回傳的新 token；失敗時 reject，由呼叫端顯示後端訊息
export function useChangePassword() {
  const dispatch = useDispatch()
  return useCallback(async ({ current, next }) => {
    const { token } = await meApi.changePassword({ currentPassword: current, newPassword: next })
    dispatch(passwordChanged({ token }))
  }, [dispatch])
}
