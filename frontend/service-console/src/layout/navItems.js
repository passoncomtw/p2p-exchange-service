// module 對應 src/screens/AdminListScreen/roles.js 的權限模組；null 表示任何管理員皆可進入
export const NAV_ITEMS = [
  { id: 'dashboard', path: '/', module: 'dashboard' },
  { id: 'orders', path: '/orders', module: 'orders' },
  // 付款異常的後端權限同訂單查詢，沿用 orders 模組
  { id: 'paymentAnomalies', path: '/payment-anomalies', module: 'orders' },
  { id: 'listings', path: '/listings', module: 'listings' },
  { id: 'wallet', path: '/wallet', module: 'wallet' },
  { id: 'merchants', path: '/merchants', module: 'merchants' },
  { id: 'members', path: '/members', module: 'members' },
  { id: 'kyc', path: '/kyc', module: 'kyc' },
  { id: 'ledger', path: '/ledger', module: 'ledger' },
  { id: 'admins', path: '/admins', module: 'admins' },
  { id: 'settings', path: '/settings', module: 'settings' },
  { id: 'platformWallet', path: '/platform-wallet', module: 'wallet' },
  // 稽核紀錄唯讀，只給超級管理員
  { id: 'auditLogs', path: '/audit-logs', module: 'audit' },
]

// 不在側邊欄、但需要頁面標題的路由
export const PAGES = [
  ...NAV_ITEMS,
  { id: 'merchantNew', path: '/merchants/new', module: 'merchants' },
  { id: 'me', path: '/me', module: null },
]
