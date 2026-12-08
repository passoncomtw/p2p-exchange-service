import { lazy } from 'react'
import { useRoutes, Navigate } from 'react-router'
import Loadable from 'src/components/Loadable'
import ProtectedRoute, { SETUP_PATH } from 'src/components/ProtectedRoute'
import MainLayout from 'src/layout/MainLayout'

const LoginScreen = Loadable(lazy(() => import('src/screens/LoginScreen')))
const SetupScreen = Loadable(lazy(() => import('src/screens/SetupScreen')))
const OrderListScreen = Loadable(lazy(() => import('src/screens/OrderListScreen')))
const ListingListScreen = Loadable(lazy(() => import('src/screens/ListingListScreen')))
const LedgerScreen = Loadable(lazy(() => import('src/screens/LedgerScreen')))
const ProfileScreen = Loadable(lazy(() => import('src/screens/ProfileScreen')))

export default function AppRoutes() {
  return useRoutes([
    // 公開路由
    {
      path: '/login',
      element: <LoginScreen />,
    },

    // 尚未完成首次設定（改密碼、綁定二次驗證）的商家只能進入此頁
    {
      path: SETUP_PATH,
      element: (
        <ProtectedRoute forSetup>
          <SetupScreen />
        </ProtectedRoute>
      ),
    },

    // 需要登入且已完成設定的路由，套用 MainLayout
    {
      path: '/',
      element: (
        <ProtectedRoute>
          <MainLayout />
        </ProtectedRoute>
      ),
      children: [
        { index: true, element: <OrderListScreen /> },
        { path: 'listings', element: <ListingListScreen /> },
        { path: 'ledger', element: <LedgerScreen /> },
        { path: 'profile', element: <ProfileScreen /> },
      ],
    },

    { path: '*', element: <Navigate to="/" replace /> },
  ])
}
