import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import 'src/i18n'
import authReducer from 'src/slices/authSlice'
import notificationReducer from 'console-web/slices/notificationSlice'
import { meApi } from 'src/apis/me'
import MeScreen from '.'

vi.mock('src/apis/me', () => ({ meApi: { profile: vi.fn(), changePassword: vi.fn() } }))

const PROFILE = {
  id: 1, username: 'admin001', name: '主管', role: 'super', mustChangePassword: false,
  recentLogins: [{ time: '2026-12-10T01:00:00Z', success: true, ip: '10.0.0.1', userAgent: 'Mozilla/5.0 (Macintosh) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36' }],
}

const renderScreen = () => {
  const store = configureStore({
    reducer: { auth: authReducer, notification: notificationReducer },
    preloadedState: {
      auth: { isAuth: true, token: 'old-token', username: 'admin001', adminId: 1, name: '主管', role: 'super', mustChangePassword: false, error: null },
    },
  })
  render(<Provider store={store}><MemoryRouter><MeScreen /></MemoryRouter></Provider>)
  return store
}

const fillPassword = ({ current, next, confirm }) => {
  fireEvent.change(screen.getByLabelText('目前密碼'), { target: { value: current } })
  fireEvent.change(screen.getByLabelText('新密碼'), { target: { value: next } })
  fireEvent.change(screen.getByLabelText('再次輸入新密碼'), { target: { value: confirm } })
}

describe('我的', () => {
  beforeEach(() => meApi.profile.mockResolvedValue(PROFILE))
  afterEach(() => vi.clearAllMocks())

  it('顯示帳號、姓名、角色與最近登入紀錄；二次驗證沒有資料來源顯示 —，登入紀錄不標示成敗', async () => {
    renderScreen()
    expect(await screen.findByText('admin001')).toBeInTheDocument()
    expect(screen.getByText('主管')).toBeInTheDocument()
    expect(screen.getByText('超級管理員')).toBeInTheDocument()
    expect(screen.getByText('10.0.0.1 · Chrome')).toBeInTheDocument()
    expect(screen.getByText('二次驗證').parentElement).toHaveTextContent('二次驗證—')
    expect(screen.queryByText('成功')).not.toBeInTheDocument()
  })

  it('更新密碼呼叫 me.changePassword 並改用新 token', async () => {
    meApi.changePassword.mockResolvedValue({ token: 'new-token', expiresIn: 3600 })
    const store = renderScreen()
    await screen.findByText('admin001')
    fillPassword({ current: 'old-pass-1', next: 'New-pass-123', confirm: 'New-pass-123' })
    fireEvent.click(screen.getByRole('button', { name: '更新密碼' }))
    await waitFor(() => expect(meApi.changePassword).toHaveBeenCalledWith({ currentPassword: 'old-pass-1', newPassword: 'New-pass-123' }))
    expect(await screen.findByText('密碼已更新')).toBeInTheDocument()
    expect(store.getState().auth.token).toBe('new-token')
  })

  it('兩次新密碼不一致時不送出', async () => {
    renderScreen()
    await screen.findByText('admin001')
    fillPassword({ current: 'old-pass-1', next: 'New-pass-123', confirm: 'New-pass-456' })
    fireEvent.click(screen.getByRole('button', { name: '更新密碼' }))
    expect(await screen.findByText('兩次輸入的新密碼不一致')).toBeInTheDocument()
    expect(meApi.changePassword).not.toHaveBeenCalled()
  })
})
