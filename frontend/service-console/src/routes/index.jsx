import { lazy } from 'react'
import { useRoutes, Navigate } from 'react-router'
import Loadable from 'src/components/Loadable'
import ProtectedRoute, { CHANGE_PASSWORD_PATH } from 'src/components/ProtectedRoute'
import { RequirePermission } from 'src/components/RequirePermission'
import MainLayout from 'src/layout/MainLayout'
import { PAGES } from 'src/layout/navItems'

const LoginScreen = Loadable(lazy(() => import('src/screens/LoginScreen')))
const ChangePasswordScreen = Loadable(lazy(() => import('src/screens/ChangePasswordScreen')))
const DashboardScreen = Loadable(lazy(() => import('src/screens/DashboardScreen')))
const MemberListScreen = Loadable(lazy(() => import('src/screens/MemberListScreen')))
const OrderListScreen = Loadable(lazy(() => import('src/screens/OrderListScreen')))
const PaymentAnomalyScreen = Loadable(lazy(() => import('src/screens/PaymentAnomalyScreen')))
const ListingListScreen = Loadable(lazy(() => import('src/screens/ListingListScreen')))
const WalletScreen = Loadable(lazy(() => import('src/screens/WalletScreen')))
const MerchantListScreen = Loadable(lazy(() => import('src/screens/MerchantListScreen')))
const MerchantNewScreen = Loadable(lazy(() => import('src/screens/MerchantNewScreen')))
const KycScreen = Loadable(lazy(() => import('src/screens/KycScreen')))
const LedgerScreen = Loadable(lazy(() => import('src/screens/LedgerScreen')))
const AdminListScreen = Loadable(lazy(() => import('src/screens/AdminListScreen')))
const SettingsScreen = Loadable(lazy(() => import('src/screens/SettingsScreen')))
const AuditLogScreen = Loadable(lazy(() => import('src/screens/AuditLogScreen')))
const MeScreen = Loadable(lazy(() => import('src/screens/MeScreen')))
const PlatformWalletScreen = Loadable(lazy(() => import('src/screens/PlatformWalletScreen')))
const FundCollectionScreen = Loadable(lazy(() => import('src/screens/FundCollectionScreen')))

const SCREENS = {
  '/': DashboardScreen,
  '/members': MemberListScreen,
  '/orders': OrderListScreen,
  '/payment-anomalies': PaymentAnomalyScreen,
  '/listings': ListingListScreen,
  '/wallet': WalletScreen,
  '/merchants': MerchantListScreen,
  '/merchants/new': MerchantNewScreen,
  '/kyc': KycScreen,
  '/ledger': LedgerScreen,
  '/admins': AdminListScreen,
  '/settings': SettingsScreen,
  '/audit-logs': AuditLogScreen,
  '/me': MeScreen,
  '/platform-wallet': PlatformWalletScreen,
  '/fund-collection': FundCollectionScreen,
}

// 每個頁面的權限模組取自 PAGES，與側邊欄共用同一份對應
const protectedChildren = PAGES.map(({ path, module }) => {
  const Screen = SCREENS[path]
  const element = <RequirePermission module={module}><Screen /></RequirePermission>
  return path === '/' ? { index: true, element } : { path: path.slice(1), element }
})

export default function AppRoutes() {
  return useRoutes([
    // 公開路由
    {
      path: '/login',
      element: <LoginScreen />,
    },

    // 須改密碼的帳號只能進入此頁
    {
      path: CHANGE_PASSWORD_PATH,
      element: (
        <ProtectedRoute forPasswordChange>
          <ChangePasswordScreen />
        </ProtectedRoute>
      ),
    },

    // 需要登入的路由，套用 MainLayout
    {
      path: '/',
      element: (
        <ProtectedRoute>
          <MainLayout />
        </ProtectedRoute>
      ),
      children: protectedChildren,
    },

    { path: '*', element: <Navigate to="/" replace /> },
  ])
}
