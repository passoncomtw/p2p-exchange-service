export const ROLES = ['super', 'cs', 'finance']

// 欄位順序對應 ROLES。前端選單、路由與僅可檢視提示皆由此表驅動（src/utils/permissions.js）；
// 後端 service/backend_permission 以 go test 逐格比對本表，修改時兩邊須一致。實際授權以後端為準。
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
  // 稽核紀錄：唯讀，只給超級管理員
  ['audit', 'view', 'none', 'none'],
  ['fund_collection', 'full', 'none', 'none'],
]
