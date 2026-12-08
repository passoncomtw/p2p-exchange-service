import { lazy } from 'react'
import { useRoutes, Navigate } from 'react-router'
import Loadable from 'src/components/Loadable'
import ProtectedRoute from 'src/components/ProtectedRoute'
import MainLayout from 'src/layout/MainLayout'

const LoginScreen = Loadable(lazy(() => import('src/screens/LoginScreen')))
const DashboardScreen = Loadable(lazy(() => import('src/screens/DashboardScreen')))
const MemberListScreen = Loadable(lazy(() => import('src/screens/MemberListScreen')))
const OrderListScreen = Loadable(lazy(() => import('src/screens/OrderListScreen')))
const ListingListScreen = Loadable(lazy(() => import('src/screens/ListingListScreen')))
const WalletScreen = Loadable(lazy(() => import('src/screens/WalletScreen')))
const MerchantListScreen = Loadable(lazy(() => import('src/screens/MerchantListScreen')))
const MerchantNewScreen = Loadable(lazy(() => import('src/screens/MerchantNewScreen')))
const KycScreen = Loadable(lazy(() => import('src/screens/KycScreen')))
const LedgerScreen = Loadable(lazy(() => import('src/screens/LedgerScreen')))
const AdminListScreen = Loadable(lazy(() => import('src/screens/AdminListScreen')))
const SettingsScreen = Loadable(lazy(() => import('src/screens/SettingsScreen')))
const MeScreen = Loadable(lazy(() => import('src/screens/MeScreen')))
const PlatformWalletScreen = Loadable(lazy(() => import('src/screens/PlatformWalletScreen')))

export default function AppRoutes() {
  return useRoutes([
    // 公開路由
    {
      path: '/login',
      element: <LoginScreen />,
    },

    // 需要登入的路由，套用 MainLayout
    {
      path: '/',
      element: (
        <ProtectedRoute>
          <MainLayout />
        </ProtectedRoute>
      ),
      children: [
        { index: true, element: <DashboardScreen /> },
        { path: 'members', element: <MemberListScreen /> },
        { path: 'orders', element: <OrderListScreen /> },
        { path: 'listings', element: <ListingListScreen /> },
        { path: 'wallet', element: <WalletScreen /> },
        { path: 'merchants', element: <MerchantListScreen /> },
        { path: 'merchants/new', element: <MerchantNewScreen /> },
        { path: 'kyc', element: <KycScreen /> },
        { path: 'ledger', element: <LedgerScreen /> },
        { path: 'admins', element: <AdminListScreen /> },
        { path: 'settings', element: <SettingsScreen /> },
        { path: 'me', element: <MeScreen /> },
        { path: 'platform-wallet', element: <PlatformWalletScreen /> },
      ],
    },

    { path: '*', element: <Navigate to="/" replace /> },
  ])
}
