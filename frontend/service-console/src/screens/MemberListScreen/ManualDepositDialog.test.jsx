import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { membersApi } from 'src/apis/members'
import notificationReducer from 'console-web/slices/notificationSlice'
import MemberListScreen from '.'

vi.mock('src/apis/members', () => ({
  membersApi: { list: vi.fn(), suspendOrdering: vi.fn(), resumeOrdering: vi.fn(), deposit: vi.fn() },
}))

const MEMBER = {
  id: 12, username: 'alice', email: '', phone: null, completedOrderCount: 0, cancelledTodayCount: 0,
  createdAt: '2026-12-01T02:00:00Z', orderSuspended: false, orderSuspendReason: '', orderSuspendedAt: null,
}

const renderScreen = (role) => {
  membersApi.list.mockResolvedValue({ list: [MEMBER], total: 1 })
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(<Provider store={store}><MemoryRouter><MemberListScreen /></MemoryRouter></Provider>)
  return store
}

const openDialog = async () => {
  fireEvent.click(await screen.findByRole('button', { name: '手動入金' }))
  return within(await screen.findByRole('dialog'))
}

describe('手動入金', () => {
  afterEach(() => vi.clearAllMocks())

  it.each(['cs', 'finance'])('%s 不顯示手動入金', async (role) => {
    renderScreen(role)
    await screen.findByText('alice')
    expect(screen.queryByRole('button', { name: '手動入金' })).not.toBeInTheDocument()
  })

  it.each(['0', '-1', 'abc', '1.1234567', ''])('金額 %s 不合規定時不送出', async (amount) => {
    renderScreen('super')
    const dialog = await openDialog()
    fireEvent.change(dialog.getByLabelText('入金金額'), { target: { value: amount } })
    fireEvent.click(dialog.getByRole('button', { name: '確認入金' }))
    expect(await dialog.findByText(/請輸入大於 0 的金額/)).toBeInTheDocument()
    expect(membersApi.deposit).not.toHaveBeenCalled()
  })

  it('超級管理員送出幣別與金額，成功後提示入金後的可用餘額', async () => {
    membersApi.deposit.mockResolvedValue({ currency: 'USDT', available_balance: '1100.5', frozen_balance: '0' })
    const store = renderScreen('super')
    const dialog = await openDialog()
    fireEvent.change(dialog.getByLabelText('入金金額'), { target: { value: ' 100.5 ' } })
    fireEvent.click(dialog.getByRole('button', { name: '確認入金' }))
    await waitFor(() => expect(membersApi.deposit).toHaveBeenCalledWith(MEMBER.id, { currency: 'USDT', amount: '100.5' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(JSON.stringify(store.getState().notification)).toContain('已為 alice 入金 100.5 USDT，目前可用餘額 1100.5')
  })
})
