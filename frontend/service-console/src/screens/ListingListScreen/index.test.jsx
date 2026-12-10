import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { listingsApi } from 'src/apis/listings'
import notificationReducer from 'console-web/slices/notificationSlice'
import ListingListScreen from '.'

vi.mock('src/apis/listings', () => ({ listingsApi: { list: vi.fn(), forceCancel: vi.fn() } }))

const SELL = {
  id: 12, type: 'sell', ownerName: '王大明商行', merchantId: 3, price: '32.5', totalAmount: '1000',
  filledAmount: '300', reservedAmount: '100', remainingAmount: '600', activeOrderCount: 2, status: 'active',
}
const BUY = { ...SELL, id: 13, type: 'buy', ownerName: '收幣商行', status: 'paused' }
const DONE = { ...SELL, id: 14, status: 'completed' }

const renderScreen = (role = 'super', list = [SELL, BUY, DONE]) => {
  listingsApi.list.mockResolvedValue({ list, total: list.length })
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(<Provider store={store}><ListingListScreen /></Provider>)
}

const rowOf = (id) => screen.getByText(`#${id}`).closest('tr')

describe('掛單管理', () => {
  afterEach(() => vi.clearAllMocks())

  it('逐批抓取後以狀態分頁與類型分頁計數、篩選', async () => {
    renderScreen('super', [SELL, BUY, DONE, { ...SELL, id: 15, status: 'cancelled' }])
    await screen.findByText('#12')
    expect(listingsApi.list).toHaveBeenCalledWith({ limit: 100, offset: 0 })
    const statusTabs = within(screen.getByRole('tablist', { name: '掛單狀態' }))
    const sideTabs = within(screen.getByRole('tablist', { name: '掛單類型' }))
    const textsOf = (tabs) => tabs.getAllByRole('tab').map((tab) => tab.textContent)
    expect(textsOf(statusTabs)).toEqual(['全部4', '上架中1', '已暫停1', '已強制下架1'])
    expect(textsOf(sideTabs)).toEqual(['全部類型4', '賣幣3', '買幣1'])

    fireEvent.click(statusTabs.getByRole('tab', { name: /^已強制下架/ }))
    expect(screen.getByText('#15')).toBeInTheDocument()
    expect(screen.queryByText('#12')).not.toBeInTheDocument()
    fireEvent.click(sideTabs.getByRole('tab', { name: /^買幣/ }))
    expect(textsOf(statusTabs)).toEqual(['全部1', '上架中0', '已暫停1', '已強制下架0'])
    expect(screen.queryByText('#15')).not.toBeInTheDocument()
    expect(listingsApi.list).toHaveBeenCalledTimes(1)
  })

  it('欄位依設計稿：類型標籤、額度三段數量，不再顯示總量', async () => {
    renderScreen()
    await screen.findByText('#12')
    const headers = screen.getAllByRole('columnheader').map((cell) => cell.textContent)
    expect(headers).toEqual(['掛單編號', '類型', '商家', '單價', '已成交 / 保留中 / 剩餘（USDT）', '進行中訂單', '狀態', '操作'])
    expect(within(rowOf(12)).getByText('賣幣')).toBeInTheDocument()
    expect(within(rowOf(12)).getByText('32.50')).toBeInTheDocument()
    expect(within(rowOf(12)).getByText('300.00 / 100.00 / 600.00')).toBeInTheDocument()
    expect(within(rowOf(13)).getByText('買幣')).toBeInTheDocument()
    expect(within(rowOf(14)).getByText('已完成')).toBeInTheDocument()
  })

  it('超級管理員只能對上架中與已暫停的掛單強制下架，送出呼叫原本的 API', async () => {
    listingsApi.forceCancel.mockResolvedValue({})
    renderScreen()
    await screen.findByText('#12')
    expect(within(rowOf(14)).queryByRole('button', { name: '強制下架' })).not.toBeInTheDocument()
    fireEvent.click(within(rowOf(13)).getByRole('button', { name: '強制下架' }))
    const dialog = within(await screen.findByRole('dialog'))
    expect(dialog.getByText(/買幣掛單沒有鎖定 USDT/)).toBeInTheDocument()
    fireEvent.click(dialog.getByRole('button', { name: '強制下架' }))
    await waitFor(() => expect(listingsApi.forceCancel).toHaveBeenCalledWith(BUY.id))
    await waitFor(() => expect(listingsApi.list).toHaveBeenCalledTimes(2))
  })

  it('賣幣掛單的確認說明列出解除鎖定的剩餘數量', async () => {
    renderScreen()
    fireEvent.click(within((await screen.findByText('#12')).closest('tr')).getByRole('button', { name: '強制下架' }))
    expect(await screen.findByText(/剩餘可購 600.00 USDT 立即解除鎖定/)).toBeInTheDocument()
  })

  it.each(['cs', 'finance'])('%s 沒有強制下架', async (role) => {
    renderScreen(role)
    await screen.findByText('#12')
    expect(screen.queryByRole('button', { name: '強制下架' })).not.toBeInTheDocument()
  })
})
