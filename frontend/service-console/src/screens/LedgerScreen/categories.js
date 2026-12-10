// 帳務流水分類：依設計稿分組，每類對應後端 wallet_ledgers.type。
// 後端只接受單一 type 篩選，含多種類型的分類以子分頁逐一選擇類型。
// 後端的 freeze、unfreeze 不區分訂單與掛單，因此合併為「鎖定／解除」。
export const LEDGER_CATEGORIES = [
  { id: 'all', types: [] },
  { id: 'deposit', types: ['crypto_deposit', 'fiat_dep_lock', 'fiat_dep_credit', 'fiat_dep_release'] },
  { id: 'release', types: ['transfer_out'] },
  { id: 'receive', types: ['transfer_in'] },
  { id: 'lock', types: ['freeze', 'unfreeze'] },
  { id: 'withdraw', types: ['crypto_withdraw', 'fee_deduct'] },
]

export const categoryCount = (category, counts, total) =>
  (category.types.length === 0 ? total : category.types.reduce((sum, type) => sum + (counts?.[type] ?? 0), 0))

const DUAL_BALANCE_TYPES = ['freeze', 'unfreeze']

const negate = (amount) => (amount.startsWith('-') ? amount.slice(1) : `-${amount}`)

// 可用與鎖定的變動：amount 針對 balanceKind 指定的餘額；freeze、unfreeze 同時使鎖定餘額反向變動相同金額
export const balanceChanges = ({ type, amount, balanceKind }) => {
  if (balanceKind === 'locked') return { available: null, locked: amount }
  return { available: amount, locked: DUAL_BALANCE_TYPES.includes(type) ? negate(amount) : null }
}
