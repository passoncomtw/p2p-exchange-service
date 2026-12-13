// module 對應 src/screens/AdminListScreen/roles.js 的權限模組；null 表示任何管理員皆可進入
// badge 為 GET /backend/dashboard 的待處理筆數欄位，大於 0 時顯示在側邊欄
export const NAV_ITEMS = [
  { id: 'dashboard', path: '/', module: 'dashboard' },
  { id: 'orders', path: '/orders', module: 'orders', badge: 'overdueReleaseCount' },
  { id: 'paymentAnomalies', path: '/payment-anomalies', module: 'orders', badge: 'pendingAnomalyCount' },
  { id: 'listings', path: '/listings', module: 'listings' },
  { id: 'wallet', path: '/wallet', module: 'wallet', badge: 'pendingWithdrawalCount' },
  { id: 'merchants', path: '/merchants', module: 'merchants' },
  { id: 'members', path: '/members', module: 'members' },
  { id: 'kyc', path: '/kyc', module: 'kyc', badge: 'pendingKycCount' },
  { id: 'ledger', path: '/ledger', module: 'ledger' },
  { id: 'admins', path: '/admins', module: 'admins' },
  { id: 'settings', path: '/settings', module: 'settings' },
  { id: 'auditLogs', path: '/audit-logs', module: 'audit' },
  { id: 'platformWallet', path: '/platform-wallet', module: 'wallet' },
  { id: 'fundCollection', path: '/fund-collection', module: 'fund_collection' },
]

// 不在側邊欄、但需要頁面標題的路由
export const PAGES = [
  ...NAV_ITEMS,
  { id: 'merchantNew', path: '/merchants/new', module: 'merchants' },
  { id: 'me', path: '/me', module: null },
]
