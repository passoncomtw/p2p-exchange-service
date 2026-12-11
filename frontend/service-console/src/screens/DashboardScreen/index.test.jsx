import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { dashboardApi } from 'src/apis/dashboard'
import { ordersApi } from 'src/apis/orders'
import notificationReducer from 'console-web/slices/notificationSlice'
import DashboardScreen from '.'

vi.mock('src/hooks/useBackendWebSocket', () => ({ useBackendWebSocket: vi.fn() }))
vi.mock('src/apis/dashboard', () => ({ dashboardApi: { summary: vi.fn() } }))
vi.mock('src/apis/orders', () => ({ ordersApi: { list: vi.fn(), detail: vi.fn(), remind: vi.fn(), forceCancel: vi.fn() } }))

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

const OVERDUE_ORDER = {
  id: 21, orderNo: 'P2P0021', listingId: 5, listingType: 'sell', status: 'paid', releaseOverdue: true, sellerId: 3, buyerId: 4,
  sellerName: '王大明商行', buyerName: '091****678', fiatAmount: '3000', cryptoAmount: '93.5', price: '32.08', remindedAt: null,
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
const kpiLabels = () => screen.getAllByText(/^(今日成交額（TWD）|今日成交筆數|進行中訂單|待處理異常|待審核下發|待審核實名)$/, { selector: 'p' })
  .filter((node) => node.parentElement.textContent !== node.textContent)
  .map((node) => node.textContent)

describe('營運總覽', () => {
  afterEach(() => vi.clearAllMocks())

  it('各項指標取自 /backend/dashboard；待處理異常為放行逾時筆數，大於 0 時標紅', async () => {
    renderScreen('super', { ...SUMMARY, overdueReleaseCount: 1 })
    ordersApi.list.mockResolvedValue({ list: [], total: 0 })
    await screen.findByText('今日成交額（TWD）')
    expect(kpi('今日成交額（TWD）')).toHaveTextContent('97,550.5')
    expect(kpi('今日成交筆數')).toHaveTextContent('12')
    expect(kpi('進行中訂單')).toHaveTextContent('4')
    expect(kpi('待處理異常')).toHaveTextContent('1')
    expect(kpi('待處理異常')).toHaveTextContent('放行逾時')
    expect(kpi('待審核下發')).toHaveTextContent('9')
    expect(kpi('待審核實名')).toHaveTextContent('2')
    expect(screen.queryByText('待審核法幣提領')).not.toBeInTheDocument()
  })

  it.each([
    ['super', ['今日成交額（TWD）', '今日成交筆數', '進行中訂單', '待處理異常', '待審核下發', '待審核實名']],
    ['cs', ['今日成交額（TWD）', '今日成交筆數', '進行中訂單', '待處理異常', '待審核實名']],
    ['finance', ['今日成交額（TWD）', '今日成交筆數', '進行中訂單', '待處理異常', '待審核下發']],
  ])('%s 只看到可檢視模組的指標', async (role, expected) => {
    ordersApi.list.mockResolvedValue({ list: [], total: 0 })
    renderScreen(role)
    await screen.findByText('今日成交額（TWD）')
    expect(kpiLabels()).toEqual(expected)
  })

  it('今日成交筆數以今天完成的訂單分賣幣與買幣', async () => {
    const now = new Date().toISOString()
    ordersApi.list.mockImplementation(async ({ tab }) => {
      const list = tab === 'completed'
        ? [{ listingType: 'sell', completedAt: now }, { listingType: 'buy', completedAt: now }, { listingType: 'sell', completedAt: '2020-01-01T00:00:00Z' }]
        : []
      return { list, total: list.length }
    })
    renderScreen('cs')
    expect(await screen.findByText('賣幣 1・買幣 1')).toBeInTheDocument()
  })

  it('沒有訂單權限時分項顯示 —', async () => {
    renderScreen('finance')
    await screen.findByText('今日成交額（TWD）')
    expect(kpi('今日成交筆數')).toHaveTextContent('賣幣 —・買幣 —')
    expect(ordersApi.list).not.toHaveBeenCalled()
  })

  it('沒有放行逾時訂單時顯示空狀態', async () => {
    ordersApi.list.mockResolvedValue({ list: [], total: 0 })
    renderScreen('cs')
    await screen.findByText('目前沒有待處理的異常訂單')
    expect(screen.queryByRole('button', { name: '處理' })).not.toBeInTheDocument()
  })

  it('收到後台事件時重新查詢指標', async () => {
    renderScreen('finance')
    await screen.findByText('今日成交額（TWD）')
    const [onMessage] = useBackendWebSocket.mock.calls.at(-1)
    act(() => onMessage({ type: 'crypto.withdrawal.changed' }))
    await waitFor(() => expect(dashboardApi.summary).toHaveBeenCalledTimes(2))
  })

  it('指標載入失敗時顯示錯誤', async () => {
    dashboardApi.summary.mockRejectedValue(new Error('boom'))
    const store = configureStore({ reducer: { auth: () => ({ role: 'finance' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><DashboardScreen /></MemoryRouter></Provider>)
    await screen.findByText('載入失敗，請稍後再試')
  })

  describe('待處理異常（放行逾時訂單）', () => {
    const OVERDUE_SUMMARY = { ...SUMMARY, overdueReleaseCount: 1 }

    it('以卡片列出狀態、訂單編號、商家・掛單類型・使用者與金額', async () => {
      ordersApi.list.mockResolvedValue({ list: [OVERDUE_ORDER], total: 1 })
      renderScreen('cs', OVERDUE_SUMMARY)
      const card = within((await screen.findByText(OVERDUE_ORDER.orderNo)).parentElement)
      expect(ordersApi.list).toHaveBeenCalledWith({ tab: 'overdue', limit: 100, offset: 0 })
      expect(card.getByText('待放行・已逾時')).toBeInTheDocument()
      expect(card.getByText('王大明商行 · 賣幣掛單 · 091****678')).toBeInTheDocument()
      expect(card.getByText('93.50 USDT · NT$ 3,000')).toBeInTheDocument()
      expect(screen.queryByRole('link', { name: '查看全部放行逾時訂單' })).not.toBeInTheDocument()
    })

    it('按「處理」開啟訂單詳情，催辦呼叫原本的 API 後重新載入指標與清單', async () => {
      ordersApi.list.mockResolvedValue({ list: [OVERDUE_ORDER], total: 1 })
      ordersApi.detail.mockResolvedValue({ ...OVERDUE_ORDER, logs: [], reminders: [] })
      ordersApi.remind.mockResolvedValue({})
      renderScreen('cs', OVERDUE_SUMMARY)
      fireEvent.click(await screen.findByRole('button', { name: '處理' }))
      const drawer = within(await screen.findByRole('dialog', { name: OVERDUE_ORDER.orderNo }))
      expect(ordersApi.detail).toHaveBeenCalledWith(OVERDUE_ORDER.id)
      fireEvent.click(await drawer.findByRole('button', { name: '再次通知商家' }))
      await waitFor(() => expect(ordersApi.remind).toHaveBeenCalledWith(OVERDUE_ORDER.id))
      await waitFor(() => expect(ordersApi.list.mock.calls.filter(([params]) => params.tab === 'overdue')).toHaveLength(2))
      expect(dashboardApi.summary).toHaveBeenCalledTimes(2)
    })

    it('列出全部放行逾時訂單', async () => {
      const orders = Array.from({ length: 25 }, (_, i) => ({ ...OVERDUE_ORDER, id: i + 1, orderNo: `P2P${2000 + i}` }))
      ordersApi.list.mockResolvedValue({ list: orders, total: 25 })
      renderScreen('super', { ...SUMMARY, overdueReleaseCount: 25 })
      expect(await screen.findAllByRole('button', { name: '處理' })).toHaveLength(25)
    })

    it('財務沒有訂單權限：不查訂單明細，只顯示筆數', async () => {
      renderScreen('finance', OVERDUE_SUMMARY)
      await screen.findByText('放行逾時訂單 1 筆')
      expect(ordersApi.list).not.toHaveBeenCalled()
      expect(screen.queryByRole('button', { name: '處理' })).not.toBeInTheDocument()
    })
  })
})
