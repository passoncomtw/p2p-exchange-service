import { useEffect } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Navigate } from 'react-router'
import { Box, CircularProgress } from '@mui/material'
import { loadProfile, selectIsAuthenticated } from 'src/slices/authSlice'

export const CHANGE_PASSWORD_PATH = '/change-password'

// 進入受保護頁面時向後端重新取得角色與須改密碼狀態（persist 的資料可能已過期）。
// forPasswordChange 只用於改密碼頁本身：須改密碼的帳號只能停在該頁。
const ProtectedRoute = ({ children, forPasswordChange = false }) => {
  const dispatch = useDispatch()
  const isAuthenticated = useSelector(selectIsAuthenticated)
  const role = useSelector((state) => state.auth.role)
  const mustChangePassword = useSelector((state) => state.auth.mustChangePassword)

  useEffect(() => {
    if (isAuthenticated) dispatch(loadProfile())
  }, [isAuthenticated, dispatch])

  if (!isAuthenticated) return <Navigate to="/login" replace />
  if (forPasswordChange) return mustChangePassword ? children : <Navigate to="/" replace />
  if (mustChangePassword) return <Navigate to={CHANGE_PASSWORD_PATH} replace />
  if (!role) {
    return (
      <Box sx={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <CircularProgress aria-label="loading" />
      </Box>
    )
  }
  return children
}

export default ProtectedRoute
