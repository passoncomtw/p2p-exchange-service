import { useSelector } from 'react-redux'
import { Navigate } from 'react-router'
import { selectIsAuthenticated } from 'src/slices/authSlice'

const ProtectedRoute = ({ children }) => {
  const isAuthenticated = useSelector(selectIsAuthenticated)
  if (isAuthenticated) return children
  return <Navigate to="/login" replace />
}

export default ProtectedRoute
