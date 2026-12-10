import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { merchantsApi } from 'src/apis/merchants'
import notificationReducer from 'console-web/slices/notificationSlice'
import MerchantListScreen from '.'

vi.mock('src/apis/merchants', () => ({
  merchantsApi: { list: vi.fn(), detail: vi.fn(), suspend: vi.fn(), resume: vi.fn() },
}))

const MERCHANT = { id: 3, name: '金穗兌換', loginEmail: 'owner@example.com', status: 'active', createdAt: '2026-12-01T00:00:00Z' }
const STATS = { activeListings: 2, pausedListings: 0, lockedAmount: '500', matchedOrders: 0, paidOrders: 1 }

const renderScreen = () => {
  const store = configureStore({ reducer: { auth: () => ({ role: 'super' }), notification: notificationReducer } })
  render(<Provider store={store}><MemoryRouter><MerchantListScreen /></MemoryRouter></Provider>)
}

describe('營運商家列表', () => {
  beforeEach(() => {
    merchantsApi.list.mockResolvedValue({
      list: [MERCHANT, { ...MERCHANT, id: 4, name: '遠東商行', status: 'suspended' }],
      total: 2,
    })
  })
  afterEach(() => vi.clearAllMocks())

  it('欄位依設計稿；後端未提供的掛單與鎖定統計以示意標記並提示', async () => {
    renderScreen()
    await screen.findByText('金穗兌換')
    expect(screen.getAllByRole('columnheader').map((cell) => cell.textContent))
      .toEqual(['商家', '登入帳號', '上架中掛單', '鎖定 USDT', '開通日期', '狀態', '操作'])
    const row = within(screen.getByText('金穗兌換').closest('tr'))
    expect(row.getAllByText('〔示意〕')).toHaveLength(2)
    expect(screen.getByRole('note')).toHaveTextContent('示意資料')
  })

  it('狀態分頁送出 status 參數', async () => {
    renderScreen()
    await screen.findByText('金穗兌換')
    fireEvent.click(screen.getByRole('tab', { name: '已停權' }))
    await waitFor(() => expect(merchantsApi.list).toHaveBeenLastCalledWith({ status: 'suspended', limit: 20, offset: 0 }))
  })

  it('列表上可直接停權，確認後呼叫 merchants.suspend 並重新載入', async () => {
    merchantsApi.detail.mockResolvedValue({ ...MERCHANT, stats: STATS })
    merchantsApi.suspend.mockResolvedValue({})
    renderScreen()
    const row = within((await screen.findByText('金穗兌換')).closest('tr'))
    fireEvent.click(row.getByRole('button', { name: '停權' }))
    const dialog = await screen.findByRole('dialog', { name: '停權商家' })
    expect(dialog).toHaveTextContent('待放行 1 筆')
    fireEvent.click(within(dialog).getByRole('button', { name: '停權' }))
    await waitFor(() => expect(merchantsApi.suspend).toHaveBeenCalledWith(3))
    await waitFor(() => expect(merchantsApi.list).toHaveBeenCalledTimes(2))
  })

  it('已停權的列顯示解除停權，確認後呼叫 merchants.resume', async () => {
    merchantsApi.resume.mockResolvedValue({})
    renderScreen()
    const row = within((await screen.findByText('遠東商行')).closest('tr'))
    fireEvent.click(row.getByRole('button', { name: '解除停權' }))
    fireEvent.click(within(await screen.findByRole('dialog', { name: '解除停權' })).getByRole('button', { name: '解除停權' }))
    await waitFor(() => expect(merchantsApi.resume).toHaveBeenCalledWith(4))
  })
})
