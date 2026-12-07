// 尚無後端 API 的模擬資料，僅存在瀏覽器記憶體，重新整理即還原
const WALLET_OWNERS = ['金穗兌換（商家）', '海港數位（商家）', '晨光資產（商家）', '青松交易（商家）']
const HISTORY_AMOUNTS = [500, 1200, 300, 2000, 800, 650, 1500, 400]

const ledgerHistory = () => Array.from({ length: 40 }, (_, i) => {
  const date = `10/${String(16 - Math.floor(i / 4)).padStart(2, '0')}`
  const time = `${date} ${String(21 - (i % 4) * 3).padStart(2, '0')}:${String((i * 23) % 60).padStart(2, '0')}`
  const amount = HISTORY_AMOUNTS[i % HISTORY_AMOUNTS.length]
  const dateCode = date.replace('/', '')
  const orderRef = `P2026${dateCode}-${1000 + i * 13}`
  const base = { id: `H${i}`, time }

  if (i % 5 === 4) {
    return { ...base, wallet: `U****${1000 + i * 37}（使用者）`, type: 'withdraw', available: 0, locked: -amount, ref: `W2026${dateCode}-${10 + i}` }
  }
  if (i % 2 === 0) {
    return { ...base, wallet: WALLET_OWNERS[i % 4], type: 'release', available: 0, locked: -amount, ref: orderRef }
  }
  return { ...base, wallet: `U****${2000 + i * 41}（使用者）`, type: 'buy', available: amount, locked: 0, ref: orderRef }
})

export const db = {
  ledger: [
    { id: 'L1', time: '10/17 11:07', wallet: '金穗兌換（商家）', type: 'release', available: 0, locked: -1000, ref: 'P20261017-3350' },
    { id: 'L2', time: '10/17 11:07', wallet: 'U****0912（使用者）', type: 'buy', available: 1000, locked: 0, ref: 'P20261017-3350' },
    { id: 'L3', time: '10/17 10:36', wallet: '晨光資產（商家）', type: 'release', available: 0, locked: -2000, ref: 'P20261017-3296' },
    { id: 'L4', time: '10/17 10:36', wallet: 'U****2245（使用者）', type: 'buy', available: 2000, locked: 0, ref: 'P20261017-3296' },
    { id: 'L5', time: '10/16 18:40', wallet: '金穗兌換（商家）', type: 'listingLock', available: -10000, locked: 10000, ref: 'AD-10255' },
    ...ledgerHistory(),
  ],
  withdrawals: [
    { id: 'W20261017-021', owner: 'U****0912（使用者）', address: 'T…8f2a', amount: 1000, time: '10/17 11:20', status: 'review' },
    { id: 'W20261017-019', owner: '海港數位（商家）', address: 'T…c41d', amount: 5000, time: '10/17 10:02', status: 'review' },
    { id: 'W20261017-024', owner: 'U****8821（使用者）', address: 'T…07be', amount: 50, time: '10/17 12:05', status: 'auto' },
    { id: 'W20261016-088', owner: 'U****2245（使用者）', address: 'T…9a13', amount: 300, time: '10/16 20:45', status: 'done' },
  ],
  deposits: [
    { id: 'D1', time: '10/17 12:40', owner: 'U****0912（使用者）', method: 'card', twd: 3250, paid: 3250, rate: 32.5, usdt: 100, ecpayNo: 'EC-TEST-0001', status: 'done' },
    { id: 'D2', time: '10/17 11:58', owner: 'U****5530（使用者）', method: 'card', twd: 1000, paid: null, rate: 32.5, usdt: null, ecpayNo: 'EC-TEST-0003', status: 'waiting' },
    { id: 'D3', time: '10/17 11:20', owner: 'U****2245（使用者）', method: 'card', twd: 5000, paid: null, rate: 32.5, usdt: null, ecpayNo: null, status: 'pending' },
    { id: 'D4', time: '10/17 11:05', owner: 'U****8821（使用者）', method: 'card', twd: 3250, paid: 3000, rate: 32.5, usdt: 92.30769230, ecpayNo: 'EC-TEST-0002', status: 'done' },
    { id: 'D5', time: '10/16 22:10', owner: 'U****1407（使用者）', method: 'card', twd: 2000, paid: null, rate: 32.5, usdt: null, ecpayNo: 'EC-TEST-0004', status: 'failed' },
    { id: 'D6', time: '10/16 10:12', owner: '金穗兌換（商家）', method: 'chain', usdt: 20000, txHash: '3f9c…a21e', status: 'done' },
    { id: 'D7', time: '10/15 16:30', owner: '晨光資產（商家）', method: 'chain', usdt: 60000, txHash: '8b07…5cd4', status: 'done' },
  ],
  merchants: [
    { id: 1, name: '金穗兌換', email: 'merchant1@example.com', entity: '[公司名稱]', contact: '[聯絡人]', since: '09/01', status: 'ok', listings: 1, locked: 19420.5, activeOrders: 2 },
    { id: 2, name: '海港數位', email: 'merchant2@example.com', entity: '[公司名稱]', contact: '[聯絡人]', since: '09/03', status: 'ok', listings: 1, locked: 11100, activeOrders: 1 },
    { id: 3, name: '青松交易', email: 'merchant3@example.com', entity: '[負責人姓名]', contact: '[聯絡人]', since: '09/10', status: 'ok', listings: 1, locked: 4150, activeOrders: 0 },
    { id: 4, name: '晨光資產', email: 'merchant4@example.com', entity: '[公司名稱]', contact: '[聯絡人]', since: '09/12', status: 'ok', listings: 1, locked: 30000, activeOrders: 0 },
    { id: 5, name: '[新開通商家]', email: 'merchant5@example.com', entity: '[公司名稱]', contact: '[聯絡人]', since: '10/16', status: 'pending', listings: 0, locked: 0, activeOrders: 0 },
    { id: 6, name: '[停權商家]', email: 'merchant6@example.com', entity: '[公司名稱]', contact: '[聯絡人]', since: '08/20', status: 'banned', listings: 0, locked: 0, activeOrders: 0 },
  ],
  kycs: [
    { uid: 'U****8821', phone: '0912***678', name: '[測試姓名 A]', idNo: 'A1*****789', time: '10/17 13:20', status: 'review', reason: '' },
    { uid: 'U****5530', phone: '0933***102', name: '[測試姓名 B]', idNo: 'B2*****456', time: '10/17 12:48', status: 'review', reason: '' },
    { uid: 'U****0912', phone: '0922***315', name: '[測試姓名 C]', idNo: 'C1*****222', time: '10/16 19:05', status: 'passed', reason: '' },
    { uid: 'U****6610', phone: '0987***540', name: '[測試姓名 D]', idNo: 'D2*****901', time: '10/16 15:30', status: 'rejected', reason: '證件照片不清楚' },
  ],
  admins: [
    { account: 'admin', name: '[系統管理員]', role: 'super', twoFactor: true, lastLogin: '10/17 09:02', active: true, self: true },
    { account: 'cs01@example.com', name: '[客服 A]', role: 'cs', twoFactor: true, lastLogin: '10/17 13:40', active: true },
    { account: 'cs02@example.com', name: '[客服 B]', role: 'cs', twoFactor: false, lastLogin: '10/16 22:15', active: true },
    { account: 'fin01@example.com', name: '[財務 A]', role: 'finance', twoFactor: true, lastLogin: '10/17 10:05', active: true },
    { account: 'cs03@example.com', name: '[離職客服]', role: 'cs', twoFactor: true, lastLogin: '09/30 18:20', active: false },
  ],
  settings: {
    paymentMinutes: '15',
    releaseAlertMinutes: '15',
    orderMinTwd: '500',
    orderMaxTwd: '',
    openOrderLimit: '1',
    dailyCancelLimit: '3',
    withdrawFee: '',
    withdrawAutoApproveUsdt: '',
    cardMinTwd: '',
    cardMaxTwd: '',
  },
  suspendedUserIds: new Set(),
  orderStats: { turnoverTwd: 97550, completedCount: 2, inProgressCount: 4 },
  abnormalOrders: [
    {
      orderNo: 'P20261017-3277', status: 'overdue', merchant: '海港數位', buyer: 'U****6610（ATM）', fiatAmount: 48720, paidAmount: 48720, cryptoAmount: 1500, listing: 'AD-10237',
      timeline: [{ at: '2026-10-17T13:02:00', event: 'created' }, { at: '2026-10-17T13:09:00', event: 'paid' }, { at: '2026-10-17T13:24:00', event: 'overdue' }],
    },
    {
      orderNo: 'P20261017-3388', status: 'overdue', merchant: '金穗兌換', buyer: 'U****1407（ATM）', fiatAmount: 9735, paidAmount: 9735, cryptoAmount: 300, listing: 'AD-10241',
      timeline: [{ at: '2026-10-17T14:12:00', event: 'created' }, { at: '2026-10-17T14:19:00', event: 'paid' }, { at: '2026-10-17T14:34:00', event: 'overdue' }],
    },
  ],
}
