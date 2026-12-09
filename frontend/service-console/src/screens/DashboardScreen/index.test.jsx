import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { render, screen, waitFor } from '@testing-library/react'
import 'src/i18n'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import notificationReducer from 'src/slices/notificationSlice'
import DashboardScreen from '.'

vi.mock('src/apis/cryptoWithdrawals', () => ({ cryptoWithdrawalsApi: { list: vi.fn() } }))
vi.mock('src/apis/dashboard', () => ({
  dashboardApi: { summary: vi.fn().mockResolvedValue({ pendingKycCount: 2, overdueReleaseCount: 0 }) },
}))

const ROW = {
  id: 7, orderNo: 'CW0007', userId: 12, username: '0912345678', amount: '150', fee: '1', receiveAmount: '149',
  createdAt: '2026-12-09T03:00:00Z', status: 'pending_review',
}

const renderScreen = (role) => {
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(
    <Provider store={store}>
      <MemoryRouter><DashboardScreen /></MemoryRouter>
    </Provider>,
  )
}

describe('營運總覽的待審核下發', () => {
  afterEach(() => vi.clearAllMocks())

  it('以 tab=pending_review 查詢，數量取 total、表格取回傳明細', async () => {
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [ROW], total: 9 })
    renderScreen('finance')
    await screen.findByText(ROW.orderNo)
    expect(cryptoWithdrawalsApi.list).toHaveBeenCalledWith(expect.objectContaining({ tab: 'pending_review', offset: 0 }))
    expect(screen.getByText('9')).toBeInTheDocument()
  })

  it('客服沒有錢包檢視權限時不呼叫，顯示 0', async () => {
    renderScreen('cs')
    await screen.findByText('目前沒有下發紀錄')
    expect(cryptoWithdrawalsApi.list).not.toHaveBeenCalled()
    await waitFor(() => expect(screen.getAllByText('0').length).toBeGreaterThan(0))
  })
})
