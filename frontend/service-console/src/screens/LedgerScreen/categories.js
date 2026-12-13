// 帳務流水分類：依設計稿分組。後端的 freeze、unfreeze 不分用途，以關聯單號前綴區分：
// 交易訂單 P2P、下發單 CW、掛單 L。
const ORDER_REF = 'P2P'
const WITHDRAWAL_REF = 'CW'
const LISTING_REF = 'L'

const types = (...names) => names.map((type) => ({ type }))
const lockPair = (ref) => [{ type: 'freeze', ref }, { type: 'unfreeze', ref }]

export const LEDGER_CATEGORIES = [
  { id: 'all', sources: [{ type: '' }] },
  { id: 'deposit', sources: types('crypto_deposit', 'fiat_dep_credit', 'fiat_dep_lock', 'fiat_dep_release', 'deposit', 'fiat_deposit') },
  { id: 'release', sources: types('transfer_out') },
  { id: 'receive', sources: types('transfer_in') },
  { id: 'order', sources: lockPair(ORDER_REF) },
  { id: 'withdraw', sources: [...types('crypto_withdraw', 'fee_deduct', 'network_fee_deduct', 'withdraw', 'fiat_withdraw'), ...lockPair(WITHDRAWAL_REF)] },
  { id: 'listing', sources: lockPair(LISTING_REF) },
]

export const REF_PREFIXES = ['', ORDER_REF, WITHDRAWAL_REF, LISTING_REF]

// countsByRef: 關聯單號前綴 -> 後端依類型統計的筆數（'' 為不限單號）
export const categoryCount = ({ id, sources }, countsByRef) => {
  if (id === 'all') return Object.values(countsByRef[''] ?? {}).reduce((sum, n) => sum + n, 0)
  return sources.reduce((sum, { type, ref = '' }) => sum + (countsByRef[ref]?.[type] ?? 0), 0)
}

const DUAL_BALANCE_TYPES = ['freeze', 'unfreeze']

const negate = (amount) => (amount.startsWith('-') ? amount.slice(1) : `-${amount}`)

// 可用與鎖定的變動：amount 針對 balanceKind 指定的餘額；freeze、unfreeze 同時使鎖定餘額反向變動相同金額
export const balanceChanges = ({ type, amount, balanceKind }) => {
  if (balanceKind === 'locked') return { available: null, locked: amount }
  return { available: amount, locked: DUAL_BALANCE_TYPES.includes(type) ? negate(amount) : null }
}

// 鎖定與解除的名稱依關聯單號類型區分
export const typeLabelKey = ({ type, refKind }) => (DUAL_BALANCE_TYPES.includes(type) ? `${type}_${refKind}` : type)

// 訂單的解除鎖定可能來自買幣訂單，也可能來自掛單已下架的賣幣訂單，無法判定掛單類型
export const listingSideOf = ({ type, refKind }) => {
  if (!DUAL_BALANCE_TYPES.includes(type)) return null
  if (refKind === 'listing') return 'sell'
  return refKind === 'order' && type === 'freeze' ? 'buy' : null
}
