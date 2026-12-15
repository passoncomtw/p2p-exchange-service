import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import { depositsApi } from 'src/apis/deposits'
import notificationReducer from 'console-web/slices/notificationSlice'
import WalletScreen from '.'

vi.mock('src/apis/cryptoWithdrawals', () => ({
  cryptoWithdrawalsApi: { list: vi.fn(), approve: vi.fn(), reject: vi.fn() },
}))
vi.mock('src/apis/settings', () => ({ settingsApi: { get: vi.fn() } }))
vi.mock('src/apis/deposits', () => ({
  depositsApi: { listCrypto: vi.fn(), listFiat: vi.fn() },
}))

const CRYPTO = {
  id: 1, orderNo: 'CD0001', userId: 12, username: '0912345678', depositAddress: 'TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf',
  currency: 'USDT', amount: '150.5', txHash: '9f2c1b7e5a3d', status: 'confirmed',
  createdAt: '2026-12-09T03:00:00Z', confirmedAt: '2026-12-09T03:05:00Z',
}
const FIAT = {
  id: 5, merchantTradeNo: 'FD0005', userId: 13, username: '0922333444', amount: '1000', paidAmount: '1000', exchangeRate: '32.5',
  lockedUsdt: '30.76923076923076923', creditedUsdt: '30.76923076923076923', ecpayOrderNo: 'EC20261209001', status: 'credited',
  createdAt: '2026-12-09T03:00:00Z', expiresAt: '2026-12-09T03:30:00Z', paidAt: '2026-12-09T03:05:00Z',
}
const FIAT_STATUS_LABELS = [
  ['waiting_payment', '待付款'],
  ['awaiting_result', '等待結果'],
  ['credited', '已入帳'],
  ['incomplete', '未完成'],
]

const renderDeposits = async ({ role = 'finance', crypto = [CRYPTO], fiat = [FIAT], total } = {}) => {
  cryptoWithdrawalsApi.list.mockResolvedValue({ list: [], total: 0 })
  depositsApi.listCrypto.mockResolvedValue({ list: crypto, total: total ?? crypto.length })
  depositsApi.listFiat.mockResolvedValue({ list: fiat, total: total ?? fiat.length })
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(
    <Provider store={store}>
      <MemoryRouter><WalletScreen /></MemoryRouter>
    </Provider>,
  )
  fireEvent.click(screen.getByRole('tab', { name: /^充值列表/ }))
}

describe('營運充值列表', () => {
  afterEach(() => vi.clearAllMocks())

  it('兩種充值逐批抓取全部狀態，合併依時間由新到舊排列，每頁 20 筆', async () => {
    const crypto = Array.from({ length: 25 }, (_, i) => ({ ...CRYPTO, id: i + 1, txHash: `tx${i}`, createdAt: new Date(Date.UTC(2026, 11, 1, 0, i)).toISOString() }))
    await renderDeposits({ crypto, fiat: [{ ...FIAT, createdAt: '2026-12-09T03:00:00Z' }] })
    expect(await screen.findByText(FIAT.ecpayOrderNo)).toBeInTheDocument()
    expect(depositsApi.listCrypto).toHaveBeenCalledWith({ status: 'all', limit: 100, offset: 0 })
    expect(depositsApi.listFiat).toHaveBeenCalledWith({ status: 'all', limit: 100, offset: 0 })
    const rows = screen.getAllByRole('row').slice(1)
    expect(rows).toHaveLength(20)
    expect(rows[0]).toHaveTextContent(FIAT.ecpayOrderNo)
    expect(rows[1]).toHaveTextContent('tx24')
    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    expect(screen.getAllByRole('row').slice(1)).toHaveLength(6)
  })

  it('幣別選單只有 USDT 可選，其餘標示未開放', async () => {
    await renderDeposits()
    const select = screen.getByRole('combobox', { name: '幣別' })
    const options = within(select).getAllByRole('option')
    expect(options.map((option) => option.textContent)).toEqual(['USDT', 'ETH（未開放）', 'TWD（未開放）', 'HKD（未開放）'])
    expect(options.map((option) => option.disabled)).toEqual([false, true, true, true])
  })

  it('單一表格依設計稿欄位顯示鏈上與信用卡，另有操作欄，不適用的欄位顯示 —', async () => {
    await renderDeposits()
    const chain = [...(await screen.findByText(CRYPTO.txHash)).closest('tr').cells].map((cell) => cell.textContent)
    const card = [...screen.getByText(FIAT.ecpayOrderNo).closest('tr').cells].map((cell) => cell.textContent)
    expect(screen.getAllByRole('columnheader').map((cell) => cell.textContent))
      .toEqual(['時間', '錢包', '方式', '數量 USDT', '鏈上交易', '訂單金額 TWD', '實付金額 TWD', '訂單匯率', '綠界交易編號', '狀態', ''])
    expect(chain.slice(1)).toEqual(['0912345678', '鏈上', '150.50', CRYPTO.txHash, '—', '—', '—', '—', '已入帳', ''])
    expect(card.slice(1)).toEqual(['0922333444', '信用卡', '30.76', '—', '1,000', '1,000', '32.50', FIAT.ecpayOrderNo, '已入帳', ''])
  })

  it('兩種充值的對外狀態顯示中文標籤，未入帳的欄位顯示 —', async () => {
    const rows = FIAT_STATUS_LABELS.map(([status], index) => ({
      ...FIAT, id: index + 1, ecpayOrderNo: `EC${index}`, status,
      ...(status === 'credited' ? {} : { paidAmount: null, creditedUsdt: null, paidAt: null }),
    }))
    await renderDeposits({ fiat: rows, crypto: [{ ...CRYPTO, status: 'pending', confirmedAt: null }] })
    await screen.findByText('EC0')
    rows.forEach((row) => {
      const label = FIAT_STATUS_LABELS.find(([status]) => status === row.status)[1]
      expect(within(screen.getByText(row.ecpayOrderNo).closest('tr')).getByText(label)).toBeInTheDocument()
    })
    expect(screen.getByText('等待鏈上確認')).toBeInTheDocument()
    expect(within(screen.getByText('EC0').closest('tr')).getAllByText('—').length).toBeGreaterThanOrEqual(3)
  })

  it('載入失敗顯示錯誤而不是空列表', async () => {
    depositsApi.listCrypto.mockRejectedValue(new Error('boom'))
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [], total: 0 })
    const store = configureStore({ reducer: { auth: () => ({ role: 'finance' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><WalletScreen /></MemoryRouter></Provider>)
    fireEvent.click(screen.getByRole('tab', { name: /^充值列表/ }))
    expect(await screen.findByText('載入失敗，請稍後再試')).toBeInTheDocument()
    expect(screen.queryByText('目前沒有充值紀錄')).not.toBeInTheDocument()
  })

  it('沒有資料時顯示空狀態', async () => {
    await renderDeposits({ crypto: [], fiat: [] })
    expect(await screen.findByText('目前沒有充值紀錄')).toBeInTheDocument()
  })
})
