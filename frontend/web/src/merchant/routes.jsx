import { useRoutes, Navigate } from 'react-router'
import ProtectedRoute from 'src/components/ProtectedRoute'
import MerchantLayout from 'src/merchant/components/MerchantLayout'
import LoginScreen from 'src/merchant/screens/LoginScreen'
import OrdersScreen from 'src/merchant/screens/OrdersScreen'
import ListingsScreen from 'src/merchant/screens/ListingsScreen'
import LedgerScreen from 'src/merchant/screens/LedgerScreen'
import ProfileScreen from 'src/merchant/screens/ProfileScreen'

export default function AppRoutes() {
  return useRoutes([
    { path: '/login', element: <LoginScreen /> },
    {
      path: '/',
      element: (
        <ProtectedRoute>
          <MerchantLayout />
        </ProtectedRoute>
      ),
      children: [
        { index: true, element: <OrdersScreen /> },
        { path: 'listings', element: <ListingsScreen /> },
        { path: 'ledger', element: <LedgerScreen /> },
        { path: 'profile', element: <ProfileScreen /> },
      ],
    },
    { path: '*', element: <Navigate to="/" replace /> },
  ])
}
