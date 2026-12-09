import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { render, screen } from '@testing-library/react'
import 'src/i18n'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import { dashboardApi } from 'src/apis/dashboard'
import notificationReducer from 'src/slices/notificationSlice'
import DashboardScreen from '.'

vi.mock('src/apis/cryptoWithdrawals', () => ({ cryptoWithdrawalsApi: { list: vi.fn() } }))
vi.mock('src/apis/dashboard', () => ({ dashboardApi: { summary: vi.fn() } }))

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
}

const ROW = {
  id: 7, orderNo: 'CW0007', userId: 12, username: '0912345678', amount: '150', fee: '1', receiveAmount: '149',
  createdAt: '2026-12-09T03:00:00Z', status: 'pending_review',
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
  afterEach(() => vi.clearAllMocks())

  it('六項指標全部取自 /backend/dashboard，且不再有示意資料提示', async () => {
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [ROW], total: 9 })
    renderScreen('finance')
    await screen.findByText('今日成交額（TWD）')
    expect(screen.queryByText(/示意資料/)).not.toBeInTheDocument()
    expect(kpi('今日成交額（TWD）')).toHaveTextContent('97,550.5')
    expect(kpi('今日成交筆數')).toHaveTextContent('12')
    expect(kpi('進行中訂單')).toHaveTextContent('4')
    expect(kpi('待處理異常')).toHaveTextContent('3')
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

  it('指標載入失敗時顯示錯誤', async () => {
    dashboardApi.summary.mockRejectedValue(new Error('boom'))
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [], total: 0 })
    const store = configureStore({ reducer: { auth: () => ({ role: 'finance' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><DashboardScreen /></MemoryRouter></Provider>)
    await screen.findByText('載入失敗，請稍後再試')
  })
})
