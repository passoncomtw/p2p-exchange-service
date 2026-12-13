import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { membersApi } from 'src/apis/members'
import notificationReducer from 'console-web/slices/notificationSlice'
import MemberListScreen from '.'

vi.mock('src/apis/members', () => ({ membersApi: { list: vi.fn(), suspendOrdering: vi.fn(), resumeOrdering: vi.fn(), deposit: vi.fn() } }))

const MEMBER = {
  id: 12, username: '091****678', email: '', phone: '091****678', completedOrderCount: 7, cancelledTodayCount: 2,
  createdAt: '2026-12-01T02:00:00Z', updatedAt: '2026-12-01T02:00:00Z',
  orderSuspended: false, orderSuspendReason: '', orderSuspendedAt: null,
}
const LEGACY = { ...MEMBER, id: 3, username: 'testdemo001', email: 'a@example.com', phone: null, completedOrderCount: 0, cancelledTodayCount: 0 }
const SUSPENDED = {
  ...MEMBER, id: 5, username: 'blocked', phone: null, orderSuspended: true, orderSuspendReason: '交易糾紛處理中',
  orderSuspendedAt: '2026-12-08T04:30:00Z',
}

const renderScreen = (role = 'cs') => {
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(<Provider store={store}><MemoryRouter><MemberListScreen /></MemoryRouter></Provider>)
  return store
}

const rowOf = (uid) => within(screen.getAllByRole('row').find((row) => row.cells[0]?.textContent === String(uid)))

describe('營運使用者管理', () => {
  beforeEach(() => membersApi.list.mockResolvedValue({ list: [MEMBER, LEGACY, SUSPENDED], total: 3 }))
  afterEach(() => vi.clearAllMocks())

  it('欄位依設計稿，不提供搜尋；客服沒有手動入金', async () => {
    renderScreen('cs')
    await screen.findByText('091****678')
    expect(membersApi.list).toHaveBeenLastCalledWith({ limit: 20, offset: 0 })
    expect(screen.getAllByRole('columnheader').map((cell) => cell.textContent))
      .toEqual(['UID', '手機號碼', '完成訂單', '今日取消', '狀態', '操作'])
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '手動入金' })).not.toBeInTheDocument()
  })

  it('顯示遮蔽後的手機號碼、完成訂單數與今日取消次數；沒有手機號碼顯示 —', async () => {
    renderScreen()
    await screen.findByText('091****678')
    const masked = rowOf(12)
    expect(masked.getByText('7')).toBeInTheDocument()
    expect(masked.getByText('2')).toBeInTheDocument()
    expect(rowOf(3).getByText('—')).toBeInTheDocument()
  })

  it('下單狀態：正常與暫停，不附原因與時間', async () => {
    renderScreen()
    await screen.findByText('091****678')
    expect(rowOf(3).getByText('正常')).toBeInTheDocument()
    expect(rowOf(5).getByText('暫停下單')).toBeInTheDocument()
    expect(rowOf(5).queryByText(/交易糾紛處理中|暫停時間/)).not.toBeInTheDocument()
  })

  it('暫停下單填寫原因後呼叫 members.suspendOrdering', async () => {
    membersApi.suspendOrdering.mockResolvedValue({})
    renderScreen()
    await screen.findByText('091****678')
    fireEvent.click(rowOf(12).getByRole('button', { name: '暫停下單' }))
    const dialog = within(await screen.findByRole('dialog'))
    fireEvent.change(dialog.getByLabelText(/暫停原因/), { target: { value: ' 交易糾紛 ' } })
    fireEvent.click(dialog.getByRole('button', { name: '暫停下單' }))
    await waitFor(() => expect(membersApi.suspendOrdering).toHaveBeenCalledWith(12, '交易糾紛'))
  })

  it('暫停中的使用者按恢復下單會呼叫 API 並重新載入；已暫停者不提供暫停按鈕', async () => {
    membersApi.resumeOrdering.mockResolvedValue({})
    renderScreen()
    await screen.findByText('091****678')
    const row = rowOf(5)
    expect(row.queryByRole('button', { name: '暫停下單' })).not.toBeInTheDocument()
    fireEvent.click(row.getByRole('button', { name: '恢復下單' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    await waitFor(() => expect(membersApi.resumeOrdering).toHaveBeenCalledWith(SUSPENDED.id))
    await waitFor(() => expect(membersApi.list).toHaveBeenCalledTimes(2))
  })

  it('財務沒有操作權限時不顯示暫停與恢復按鈕', async () => {
    renderScreen('finance')
    await screen.findByText('091****678')
    expect(screen.queryByRole('button', { name: '暫停下單' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '恢復下單' })).not.toBeInTheDocument()
  })

  it('超級管理員手動入金：金額須為正數，送出幣別與金額後提示', async () => {
    membersApi.deposit.mockResolvedValue({ currency: 'TWD', available_balance: '1500', frozen_balance: '0' })
    const store = renderScreen('super')
    await screen.findByText('091****678')
    fireEvent.click(rowOf(12).getByRole('button', { name: '手動入金' }))
    const dialog = within(await screen.findByRole('dialog', { name: '手動入金' }))
    const confirm = dialog.getByRole('button', { name: '確認入金' })
    expect(confirm).toBeDisabled()
    fireEvent.change(dialog.getByLabelText('金額'), { target: { value: '0' } })
    expect(confirm).toBeDisabled()
    fireEvent.change(dialog.getByLabelText('金額'), { target: { value: '-5' } })
    expect(confirm).toBeDisabled()
    fireEvent.click(dialog.getByRole('tab', { name: 'TWD' }))
    fireEvent.change(dialog.getByLabelText('金額'), { target: { value: ' 500 ' } })
    fireEvent.click(confirm)
    await waitFor(() => expect(membersApi.deposit).toHaveBeenCalledWith(12, { currency: 'TWD', amount: '500' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(JSON.stringify(store.getState().notification)).toContain('已為使用者 #12 入金 500 TWD')
  })
})
