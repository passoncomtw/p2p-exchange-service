import { useEffect } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Navigate } from 'react-router'
import { Box, CircularProgress } from '@mui/material'
import { loadProfile, rejectInactive, selectIsAuthenticated, selectNeedsSetup } from 'src/slices/authSlice'

// 進入受保護頁面時向後端重新取得狀態（persist 的資料可能已過期）。
// 尚未啟用的商家沒有可用的頁面，直接登出並提示。
const ProtectedRoute = ({ children }) => {
  const dispatch = useDispatch()
  const isAuthenticated = useSelector(selectIsAuthenticated)
  const needsSetup = useSelector(selectNeedsSetup)

  useEffect(() => {
    if (isAuthenticated) dispatch(loadProfile())
  }, [isAuthenticated, dispatch])

  useEffect(() => {
    if (isAuthenticated && needsSetup) dispatch(rejectInactive())
  }, [isAuthenticated, needsSetup, dispatch])

  if (!isAuthenticated) return <Navigate to="/login" replace />
  if (needsSetup !== false) {
    return (
      <Box sx={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <CircularProgress aria-label="loading" />
      </Box>
    )
  }
  return children
}

export default ProtectedRoute
