import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { membersApi } from 'src/apis/members'
import notificationReducer from 'console-web/slices/notificationSlice'
import MemberListScreen from '.'

vi.mock('src/apis/members', () => ({ membersApi: { list: vi.fn(), suspendOrdering: vi.fn(), resumeOrdering: vi.fn() } }))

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
}

const rowOf = (text) => screen.getByText(text, { selector: 'td *, td' }).closest('tr')

describe('營運使用者管理', () => {
  beforeEach(() => membersApi.list.mockResolvedValue({ list: [MEMBER, LEGACY, SUSPENDED], total: 3 }))
  afterEach(() => vi.clearAllMocks())

  it('顯示遮蔽後的手機號碼、完成訂單數與今日取消次數；沒有手機號碼顯示 —', async () => {
    renderScreen()
    await screen.findByText('blocked')
    const masked = within(screen.getAllByRole('row')[1])
    expect(masked.getByText('7')).toBeInTheDocument()
    expect(masked.getAllByText('091****678')).toHaveLength(2)
    expect(masked.getByText('2')).toBeInTheDocument()
    expect(within(rowOf('testdemo001')).getByText('—')).toBeInTheDocument()
  })

  it('下單狀態：正常與暫停（含原因）', async () => {
    renderScreen()
    await screen.findByText('blocked')
    expect(within(rowOf('testdemo001')).getByText('正常')).toBeInTheDocument()
    const suspended = within(rowOf('blocked'))
    expect(suspended.getByText('暫停下單')).toBeInTheDocument()
    expect(suspended.getByText('原因：交易糾紛處理中')).toBeInTheDocument()
  })

  it('暫停中的使用者按恢復下單會呼叫 API 並重新載入；已暫停者不提供暫停按鈕', async () => {
    membersApi.resumeOrdering.mockResolvedValue({})
    renderScreen()
    await screen.findByText('blocked')
    const row = within(rowOf('blocked'))
    expect(row.queryByRole('button', { name: '暫停下單' })).not.toBeInTheDocument()
    fireEvent.click(row.getByRole('button', { name: '恢復下單' }))
    const dialog = within(await screen.findByRole('dialog'))
    fireEvent.click(dialog.getByRole('button', { name: '恢復下單' }))
    await waitFor(() => expect(membersApi.resumeOrdering).toHaveBeenCalledWith(SUSPENDED.id))
    await waitFor(() => expect(membersApi.list).toHaveBeenCalledTimes(2))
  })

  it('財務沒有操作權限時不顯示暫停與恢復按鈕', async () => {
    renderScreen('finance')
    await screen.findByText('blocked')
    expect(screen.queryByRole('button', { name: '暫停下單' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '恢復下單' })).not.toBeInTheDocument()
  })
})
