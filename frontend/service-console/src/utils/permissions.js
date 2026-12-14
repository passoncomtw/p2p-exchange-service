import { PERMISSIONS, ROLES } from 'src/screens/AdminListScreen/roles'

export const LEVEL = { full: 'full', view: 'view', none: 'none' }

const LEVELS_BY_MODULE = Object.fromEntries(
  PERMISSIONS.map(([module, ...levels]) => [module, Object.fromEntries(ROLES.map((role, index) => [role, levels[index]]))]),
)

// 未知角色或模組一律視為無權限；畫面控管只為使用體驗，實際授權由後端判斷
export const levelOf = (role, module) => LEVELS_BY_MODULE[module]?.[role] ?? LEVEL.none

export const canView = (role, module) => levelOf(role, module) !== LEVEL.none

export const canOperate = (role, module) => levelOf(role, module) === LEVEL.full

// 強制下架為後端獨立權限（listing_force_cancel），只給超級管理員，權限對照表不列
export const canForceCancelListing = (role) => role === 'super'

// 手動入金為後端獨立權限（manual_deposit），只給超級管理員
export const canManualDeposit = (role) => role === 'super'

// 強制取消訂單依設計稿給超級管理員與客服；後端的 order_force_cancel 目前只放行超級管理員
export const canForceCancelOrder = (role) => role === 'super' || role === 'cs'
