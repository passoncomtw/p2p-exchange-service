// 鏈上與信用卡充值由不同端點提供，合併成單一表格的列；key 避免兩邊 id 重複
const fromCrypto = (d) => ({
  key: `chain-${d.id}`,
  method: 'chain',
  createdAt: d.createdAt,
  username: d.username,
  usdt: d.amount,
  txHash: d.txHash,
  status: d.status,
})

const fromFiat = (d) => ({
  key: `card-${d.id}`,
  id: d.id,
  method: 'card',
  createdAt: d.createdAt,
  username: d.username,
  usdt: d.creditedUsdt,
  twd: d.amount,
  paidTwd: d.paidAmount,
  rate: d.exchangeRate,
  ecpayOrderNo: d.ecpayOrderNo,
  status: d.status,
})

export const mergeDeposits = (crypto, fiat) =>
  [...crypto.map(fromCrypto), ...fiat.map(fromFiat)].sort((a, b) => new Date(b.createdAt) - new Date(a.createdAt))
