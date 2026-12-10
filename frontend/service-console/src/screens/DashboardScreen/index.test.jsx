import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import { fiatWithdrawalsApi } from 'src/apis/fiatWithdrawals'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { dashboardApi } from 'src/apis/dashboard'
import { ordersApi } from 'src/apis/orders'
import notificationReducer from 'console-web/slices/notificationSlice'
import DashboardScreen from '.'

vi.mock('src/apis/cryptoWithdrawals', () => ({ cryptoWithdrawalsApi: { list: vi.fn() } }))
vi.mock('src/apis/fiatWithdrawals', () => ({ fiatWithdrawalsApi: { list: vi.fn() } }))
vi.mock('src/hooks/useBackendWebSocket', () => ({ useBackendWebSocket: vi.fn() }))
vi.mock('src/apis/dashboard', () => ({ dashboardApi: { summary: vi.fn() } }))
vi.mock('src/apis/orders', () => ({ ordersApi: { list: vi.fn(), remind: vi.fn() } }))

const SUMMARY = {
  username: 'admin001',
  role: 'finance',
  pendingKycCount: 2,
  overdueReleaseCount: 0,
  todayTradeAmount: '97550.5',
  todayTradeCount: 12,
  activeOrderCount: 4,
  pendingAnomalyCount: 3,
  pendingWithdrawalCount: 9,
  pendingFiatWithdrawalCount: 5,
}

const FIAT_ROW = { id: 31, userId: 12, amount: '1000.00', createdAt: '2026-12-09T03:00:00Z', status: 'pending' }

const ROW = {
  id: 7, orderNo: 'CW0007', userId: 12, username: '0912345678', amount: '150', fee: '1', receiveAmount: '149',
  createdAt: '2026-12-09T03:00:00Z', status: 'pending_review',
}

const OVERDUE_ORDER = {
  id: 21, orderNo: 'P2P0021', status: 'paid', releaseOverdue: true, sellerId: 3, buyerId: 4,
  sellerName: '王大明商行', buyerName: '091****678', fiatAmount: '3000', remindedAt: null,
}

const renderScreen = (role, summary = SUMMARY) => {
  dashboardApi.summary.mockResolvedValue(summary)
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(
    <Provider store={store}>
      <MemoryRouter><DashboardScreen /></MemoryRouter>
    </Provider>,
  )
}

// 指標卡的標籤與數值是同一個容器內的相鄰段落；標籤文字在區塊標題也可能出現，取第一個（卡片）
const kpi = (label) => screen.getAllByText(label)[0].parentElement

describe('營運總覽', () => {
  beforeEach(() => fiatWithdrawalsApi.list.mockResolvedValue({ list: [], total: 0 }))
  afterEach(() => vi.clearAllMocks())

  it('各項指標全部取自 /backend/dashboard，且不再有示意資料提示', async () => {
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [ROW], total: 9 })
    renderScreen('finance')
    await screen.findByText('今日成交額（TWD）')
    expect(screen.queryByText(/示意資料/)).not.toBeInTheDocument()
    expect(kpi('今日成交額（TWD）')).toHaveTextContent('97,550.5')
    expect(kpi('今日成交筆數')).toHaveTextContent('12')
    expect(kpi('進行中訂單')).toHaveTextContent('4')
    expect(kpi('待處理異常')).toHaveTextContent('3')
    expect(kpi('待審核法幣提領')).toHaveTextContent('5')
    expect(kpi('待審核下發')).toHaveTextContent('9')
    expect(kpi('待審核實名')).toHaveTextContent('2')
  })

  it('待審核下發的明細以 tab=pending_review 查詢', async () => {
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [ROW], total: 9 })
    renderScreen('finance')
    await screen.findByText(ROW.orderNo)
    expect(cryptoWithdrawalsApi.list).toHaveBeenCalledWith(expect.objectContaining({ tab: 'pending_review', offset: 0 }))
  })

  it('客服沒有錢包檢視權限時不查下發明細，但仍看得到指標數量', async () => {
    renderScreen('cs')
    await screen.findByText('目前沒有下發紀錄')
    expect(cryptoWithdrawalsApi.list).not.toHaveBeenCalled()
    expect(kpi('待審核下發')).toHaveTextContent('9')
  })

  it('有放行逾時訂單時顯示筆數，沒有時顯示空狀態', async () => {
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [], total: 0 })
    renderScreen('finance', { ...SUMMARY, overdueReleaseCount: 2 })
    await screen.findByText('放行逾時訂單 2 筆')
  })

  it('列出待審核法幣提領，收到建立事件時重新查詢指標與清單', async () => {
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [], total: 0 })
    fiatWithdrawalsApi.list.mockResolvedValue({ list: [FIAT_ROW], total: 1 })
    renderScreen('finance')
    await screen.findByText('#31')
    expect(fiatWithdrawalsApi.list).toHaveBeenCalledWith({ status: 'pending', limit: 5, offset: 0 })
    const [onMessage] = useBackendWebSocket.mock.calls.at(-1)
    act(() => onMessage({ type: 'fiat.withdrawal.created' }))
    await waitFor(() => expect(fiatWithdrawalsApi.list).toHaveBeenCalledTimes(2))
    expect(dashboardApi.summary).toHaveBeenCalledTimes(2)
  })

  it('有訂單權限時待處理異常指標連到異常頁，沒有時不是連結', async () => {
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [], total: 0 })
    renderScreen('finance')
    await screen.findByText('待處理異常')
    expect(screen.getByText('尚未標記為已處理的付款異常')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /待處理異常/ })).not.toBeInTheDocument()
  })

  it('客服可從待處理異常指標進入異常頁', async () => {
    renderScreen('cs')
    expect(await screen.findByRole('link', { name: /待處理異常/ })).toHaveAttribute('href', '/payment-anomalies')
  })

  it('指標載入失敗時顯示錯誤', async () => {
    dashboardApi.summary.mockRejectedValue(new Error('boom'))
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [], total: 0 })
    const store = configureStore({ reducer: { auth: () => ({ role: 'finance' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><DashboardScreen /></MemoryRouter></Provider>)
    await screen.findByText('載入失敗，請稍後再試')
  })

  describe('需要介入的放行逾時訂單', () => {
    const OVERDUE_SUMMARY = { ...SUMMARY, overdueReleaseCount: 1 }

    it('客服看到訂單編號、狀態、商家、買家、金額與處理紀錄，並以 tab=overdue 查詢', async () => {
      ordersApi.list.mockResolvedValue({ list: [{ ...OVERDUE_ORDER, remindedAt: '2026-12-09T02:30:00Z' }], total: 1 })
      renderScreen('cs', OVERDUE_SUMMARY)
      const row = (await screen.findByText(OVERDUE_ORDER.orderNo)).closest('tr')
      expect(ordersApi.list).toHaveBeenCalledWith({ tab: 'overdue', limit: 5, offset: 0 })
      const cells = within(row)
      expect(cells.getByText('放行逾時')).toBeInTheDocument()
      expect(cells.getByText('王大明商行')).toBeInTheDocument()
      expect(cells.getByText('091****678')).toBeInTheDocument()
      expect(cells.getByText(/3,000/)).toBeInTheDocument()
      expect(cells.getByText(/最近催辦/)).toBeInTheDocument()
    })

    it('尚未催辦時顯示「尚未催辦」；按下通知商家放行會送出催辦並重新載入', async () => {
      ordersApi.list.mockResolvedValue({ list: [OVERDUE_ORDER], total: 1 })
      ordersApi.remind.mockResolvedValue({})
      renderScreen('cs', OVERDUE_SUMMARY)
      await screen.findByText('尚未催辦')
      fireEvent.click(screen.getByRole('button', { name: '通知商家放行' }))
      await waitFor(() => expect(ordersApi.remind).toHaveBeenCalledWith(OVERDUE_ORDER.id))
      await waitFor(() => expect(ordersApi.list).toHaveBeenCalledTimes(2))
    })

    it('財務沒有訂單權限：不查訂單明細，仍顯示筆數', async () => {
      cryptoWithdrawalsApi.list.mockResolvedValue({ list: [], total: 0 })
      renderScreen('finance', OVERDUE_SUMMARY)
      await screen.findByText('放行逾時訂單 1 筆')
      expect(ordersApi.list).not.toHaveBeenCalled()
      expect(screen.queryByRole('button', { name: '通知商家放行' })).not.toBeInTheDocument()
    })

    it('沒有逾時訂單時顯示空狀態且不查明細', async () => {
      renderScreen('cs')
      await screen.findByText('目前沒有放行逾時的訂單')
      expect(ordersApi.list).not.toHaveBeenCalledWith(expect.objectContaining({ tab: 'overdue', limit: 0 }))
    })
  })
})
