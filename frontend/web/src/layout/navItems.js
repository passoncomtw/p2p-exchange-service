export const NAV_ITEMS = [
  { id: 'dashboard', path: '/' },
  { id: 'orders', path: '/orders' },
  { id: 'listings', path: '/listings' },
  { id: 'wallet', path: '/wallet' },
  { id: 'merchants', path: '/merchants' },
  { id: 'members', path: '/members' },
  { id: 'kyc', path: '/kyc' },
  { id: 'ledger', path: '/ledger' },
  { id: 'admins', path: '/admins' },
  { id: 'settings', path: '/settings' },
  { id: 'platformWallet', path: '/platform-wallet' },
]

// 不在側邊欄、但需要頁面標題的路由
export const PAGES = [
  ...NAV_ITEMS,
  { id: 'merchantNew', path: '/merchants/new' },
  { id: 'me', path: '/me' },
]
