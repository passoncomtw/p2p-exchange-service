export const ROLES = ['super', 'cs', 'finance']

// 欄位順序對應 ROLES；僅供顯示，前端目前不做權限控管
export const PERMISSIONS = [
  ['dashboard', 'full', 'view', 'view'],
  ['orders', 'full', 'full', 'none'],
  ['listings', 'full', 'none', 'none'],
  ['wallet', 'full', 'none', 'full'],
  ['merchants', 'full', 'none', 'none'],
  ['members', 'full', 'full', 'none'],
  ['kyc', 'full', 'full', 'none'],
  ['ledger', 'full', 'none', 'view'],
  ['admins', 'full', 'none', 'none'],
  ['settings', 'full', 'none', 'none'],
]
