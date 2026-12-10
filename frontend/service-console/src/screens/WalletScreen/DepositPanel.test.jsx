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
  fireEvent.click(screen.getByRole('tab', { name: '充值列表' }))
}

describe('營運充值列表', () => {
  afterEach(() => vi.clearAllMocks())

  it('預設鏈上充值，不提供狀態篩選，查詢全部狀態並分頁', async () => {
    await renderDeposits({ total: 45 })
    await screen.findByText(CRYPTO.txHash)
    expect(depositsApi.listCrypto).toHaveBeenLastCalledWith({ status: 'all', limit: 20, offset: 0 })
    expect(depositsApi.listFiat).not.toHaveBeenCalled()
    expect(screen.queryByRole('tab', { name: '入帳失敗' })).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await waitFor(() => expect(depositsApi.listCrypto).toHaveBeenLastCalledWith({ status: 'all', limit: 20, offset: 20 }))
  })

  it('幣別選單只有 USDT 可選，其餘標示未開放', async () => {
    await renderDeposits()
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '幣別' }))
    const options = screen.getAllByRole('option').map((option) => option.textContent)
    expect(options).toEqual(['USDT', 'ETH（未開放）', 'TWD（未開放）', 'HKD（未開放）'])
  })

  it('鏈上充值顯示時間、錢包、數量、鏈上交易與狀態', async () => {
    await renderDeposits({ crypto: [CRYPTO, { ...CRYPTO, id: 2, txHash: 'abc999', status: 'pending', confirmedAt: null }] })
    const cells = within((await screen.findByText(CRYPTO.txHash)).closest('tr'))
    expect(cells.getByText('0912345678 (#12)')).toBeInTheDocument()
    expect(cells.getByText('150.50')).toBeInTheDocument()
    expect(cells.getByText('已入帳')).toBeInTheDocument()
    expect(screen.getAllByRole('columnheader').map((cell) => cell.textContent)).toEqual(['時間', '錢包', '數量 USDT', '鏈上交易', '狀態'])
    expect(screen.getByText('等待鏈上確認')).toBeInTheDocument()
  })

  it('切到信用卡充值改打信用卡 API，顯示金額、匯率與綠界交易編號', async () => {
    await renderDeposits()
    await screen.findByText(CRYPTO.txHash)
    fireEvent.click(screen.getByRole('tab', { name: '信用卡充值' }))
    const cells = within((await screen.findByText(FIAT.ecpayOrderNo)).closest('tr'))
    expect(depositsApi.listFiat).toHaveBeenLastCalledWith({ status: 'all', limit: 20, offset: 0 })
    expect(cells.getByText('0922333444 (#13)')).toBeInTheDocument()
    expect(cells.getAllByText('1,000')).toHaveLength(2)
    expect(cells.getByText('32.5')).toBeInTheDocument()
    expect(cells.getAllByText('30.76')).toHaveLength(2)
    expect(cells.getByText('已入帳')).toBeInTheDocument()
  })

  it('信用卡四種對外狀態顯示中文標籤，缺少的欄位顯示破折號', async () => {
    const rows = FIAT_STATUS_LABELS.map(([status], index) => ({
      ...FIAT, id: index + 1, ecpayOrderNo: `EC${index}`, status,
      ...(status === 'credited' ? {} : { paidAmount: null, creditedUsdt: null, paidAt: null }),
    }))
    await renderDeposits({ fiat: rows })
    fireEvent.click(screen.getByRole('tab', { name: '信用卡充值' }))
    await screen.findByText('EC0')
    rows.forEach((row) => {
      const label = FIAT_STATUS_LABELS.find(([status]) => status === row.status)[1]
      expect(within(screen.getByText(row.ecpayOrderNo).closest('tr')).getByText(label)).toBeInTheDocument()
    })
    expect(within(screen.getByText('EC0').closest('tr')).getAllByText('—').length).toBeGreaterThanOrEqual(2)
  })

  it('載入失敗顯示錯誤而不是空列表', async () => {
    depositsApi.listCrypto.mockRejectedValue(new Error('boom'))
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [], total: 0 })
    const store = configureStore({ reducer: { auth: () => ({ role: 'finance' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><WalletScreen /></MemoryRouter></Provider>)
    fireEvent.click(screen.getByRole('tab', { name: '充值列表' }))
    expect(await screen.findByText('載入失敗，請稍後再試')).toBeInTheDocument()
    expect(screen.queryByText('目前沒有充值紀錄')).not.toBeInTheDocument()
  })

  it('沒有資料時顯示空狀態', async () => {
    await renderDeposits({ crypto: [] })
    expect(await screen.findByText('目前沒有充值紀錄')).toBeInTheDocument()
  })
})
