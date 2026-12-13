import { EMPTY, toUnits } from './money'

export const formatTime = (iso) => {
  if (!iso) return EMPTY
  return new Date(iso).toLocaleString('en-US', {
    month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).replace(',', '')
}

// 待放行由後端判定：可放行的訂單才有 releasableAmount（建立時已有放行期限的 matched，或賣幣掛單的 paid 舊資料）
export const canRelease = (order) => order.releasableAmount != null

// 待放行訂單的狀態：v1.0.0 起建立即待放行（matched），paid 為舊資料
export const PENDING_RELEASE_STATUSES = ['matched', 'paid']

export const pendingReleaseCount = (statusCounts) => (statusCounts
  ? PENDING_RELEASE_STATUSES.reduce((total, status) => total + (statusCounts[status] ?? 0), 0)
  : 0)

// 放行逾時由後端判定，不是訂單狀態，僅供顯示與分頁
export const orderStatus = (order) => {
  if (order.releaseOverdue) return 'overdue'
  return canRelease(order) ? 'pending' : order.status
}

export const formatListingId = (id) => `AD-${id}`

export const maskUid = (id) => `U****${String(id).padStart(4, '0').slice(-4)}`

// 掛單額度：成交與保留取後端依訂單加總的值，剩餘取掛單本身（下架後已解除鎖定）
export const listingUsage = (listing, amounts) => ({
  sold: toUnits(amounts?.soldAmount ?? '0'),
  reserved: toUnits(amounts?.reservedAmount ?? '0'),
  remaining: listing.status === 'cancelled' ? 0n : toUnits(listing.remainingAmount),
  total: toUnits(listing.totalAmount),
})

// 帳本 amount 的正負號依異動的那個餘額而定，換算成可用與鎖定兩欄；分類由伺服端篩選，前端只負責顯示
const AVAILABLE = (a) => [a, 0n]
const LOCKED = (a) => [0n, a]
const LEDGER_MOVES = {
  freeze: (a) => [a, -a],
  unfreeze: (a) => [a, -a],
  transfer_out: LOCKED,
  transfer_in: AVAILABLE,
  deposit: AVAILABLE,
  crypto_deposit: AVAILABLE,
  fiat_deposit: AVAILABLE,
  fiat_dep_lock: LOCKED,
  fiat_dep_credit: AVAILABLE,
  fiat_dep_release: LOCKED,
  withdraw: LOCKED,
  crypto_withdraw: LOCKED,
  fiat_withdraw: LOCKED,
  fee_deduct: LOCKED,
  network_fee_deduct: LOCKED,
}

// 後端流水沒有 id，列的 key 以本頁序號代替
export const toLedgerRow = (entry, index) => {
  const [available, locked] = (LEDGER_MOVES[entry.type] ?? AVAILABLE)(toUnits(entry.amount))
  return {
    id: index,
    time: entry.createdAt,
    type: entry.type,
    available,
    locked,
    ref: entry.refOrderNo || '',
  }
}

// 提幣的鎖定與解除以單號前綴區分，其餘鎖定與解除來自掛單
const WITHDRAWAL_REF_PREFIX = 'CW'

export const ledgerTypeKey = ({ type, ref }) => (
  (type === 'freeze' || type === 'unfreeze') && ref.startsWith(WITHDRAWAL_REF_PREFIX) ? `${type}_withdraw` : type
)
