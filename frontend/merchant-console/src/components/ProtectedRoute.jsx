import { useEffect } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Navigate } from 'react-router'
import { Box, CircularProgress } from '@mui/material'
import { loadProfile, selectIsAuthenticated, selectNeedsSetup } from 'src/slices/authSlice'

export const SETUP_PATH = '/setup'

// 進入受保護頁面時向後端重新取得狀態與設定進度（persist 的資料可能已過期）。
// forSetup 只用於首次設定頁本身：未完成設定的商家只能停在該頁，已完成的導回首頁。
const ProtectedRoute = ({ children, forSetup = false }) => {
  const dispatch = useDispatch()
  const isAuthenticated = useSelector(selectIsAuthenticated)
  const needsSetup = useSelector(selectNeedsSetup)

  useEffect(() => {
    if (isAuthenticated) dispatch(loadProfile())
  }, [isAuthenticated, dispatch])

  if (!isAuthenticated) return <Navigate to="/login" replace />
  if (needsSetup === null) {
    return (
      <Box sx={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <CircularProgress aria-label="loading" />
      </Box>
    )
  }
  if (forSetup) return needsSetup ? children : <Navigate to="/" replace />
  if (needsSetup) return <Navigate to={SETUP_PATH} replace />
  return children
}

export default ProtectedRoute
