import { configureStore } from '@reduxjs/toolkit'
import createSagaMiddleware from 'redux-saga'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import 'src/i18n'
import authReducer from 'src/slices/authSlice'
import notificationReducer from 'console-web/slices/notificationSlice'
import rootSaga from 'src/sagas/rootSaga'
import { loginApi } from 'src/apis/auth'
import { meApi } from 'src/apis/me'
import LoginScreen from 'src/screens/LoginScreen'
import ChangePasswordScreen from 'src/screens/ChangePasswordScreen'
import { dropPassword, heldPassword, holdPassword } from 'src/utils/pendingPassword'
import { signOut } from 'src/slices/authSlice'

vi.mock('src/apis/auth', () => ({ loginApi: vi.fn() }))
vi.mock('src/apis/me', () => ({ meApi: { profile: vi.fn(), changePassword: vi.fn() } }))

const renderWithStore = (ui, auth = {}) => {
  const sagaMiddleware = createSagaMiddleware()
  const store = configureStore({
    reducer: { auth: authReducer, notification: notificationReducer },
    preloadedState: {
      auth: { isAuth: false, token: null, username: null, adminId: null, name: null, role: null, mustChangePassword: false, error: null, ...auth },
    },
    middleware: (getDefault) => getDefault().concat(sagaMiddleware),
  })
  sagaMiddleware.run(rootSaga)
  render(<Provider store={store}><MemoryRouter>{ui}</MemoryRouter></Provider>)
  return store
}

describe('登入頁', () => {
  afterEach(() => vi.clearAllMocks())

  it('依設計稿顯示文案', () => {
    renderWithStore(<LoginScreen />)
    expect(screen.getByRole('heading', { name: '營運後台登入' })).toBeInTheDocument()
    expect(screen.getByText('僅限平台營運與客服人員使用。')).toBeInTheDocument()
    expect(screen.getByLabelText('帳號')).toHaveAttribute('placeholder', 'admin')
    expect(screen.getByText('系統預設管理員帳號為 admin，首次登入須修改預設密碼。')).toBeInTheDocument()
  })

  it('送出時呼叫原本的登入 API', async () => {
    loginApi.mockResolvedValue({ data: { data: { token: 't1', mustChangePassword: false } } })
    const store = renderWithStore(<LoginScreen />)
    fireEvent.change(screen.getByLabelText('帳號'), { target: { value: 'admin001' } })
    fireEvent.change(screen.getByLabelText('密碼'), { target: { value: 'secret-pass' } })
    fireEvent.click(screen.getByRole('button', { name: '登入' }))
    await waitFor(() => expect(loginApi).toHaveBeenCalledWith({ username: 'admin001', password: 'secret-pass' }))
    await waitFor(() => expect(store.getState().auth.token).toBe('t1'))
  })
})

describe('強制改密碼頁', () => {
  beforeEach(() => dropPassword())
  afterEach(() => vi.clearAllMocks())

  const AUTH = { isAuth: true, token: 'old', username: 'admin001', mustChangePassword: true }
  const fill = (next, confirm, current) => {
    if (current !== undefined) fireEvent.change(screen.getByLabelText('目前密碼'), { target: { value: current } })
    fireEvent.change(screen.getByLabelText('新密碼'), { target: { value: next } })
    fireEvent.change(screen.getByLabelText('再次輸入新密碼'), { target: { value: confirm } })
  }
  const submit = () => fireEvent.click(screen.getByRole('button', { name: '更新密碼並進入後台' }))

  it('登入後須改密碼時只填新密碼，以暫存的登入密碼送出，成功後清除', async () => {
    loginApi.mockResolvedValue({ data: { data: { token: 'old', mustChangePassword: true } } })
    meApi.changePassword.mockResolvedValue({ token: 'new-token' })
    const store = renderWithStore(<LoginScreen />)
    fireEvent.change(screen.getByLabelText('帳號'), { target: { value: 'admin' } })
    fireEvent.change(screen.getByLabelText('密碼'), { target: { value: 'Initial-pass-1' } })
    fireEvent.click(screen.getByRole('button', { name: '登入' }))
    await waitFor(() => expect(store.getState().auth.token).toBe('old'))
    expect(JSON.stringify(store.getState())).not.toContain('Initial-pass-1')
    expect(JSON.stringify(localStorage)).not.toContain('Initial-pass-1')

    render(<Provider store={store}><MemoryRouter><ChangePasswordScreen /></MemoryRouter></Provider>)
    expect(screen.queryByLabelText('目前密碼')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '登出' })).not.toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('你正在使用預設密碼，請先設定新密碼。')
    fill('New-pass-123', 'New-pass-123')
    submit()

    await waitFor(() => expect(meApi.changePassword).toHaveBeenCalledWith({ currentPassword: 'Initial-pass-1', newPassword: 'New-pass-123' }))
    await waitFor(() => expect(store.getState().auth.token).toBe('new-token'))
    expect(store.getState().auth.mustChangePassword).toBe(false)
    expect(heldPassword()).toBeNull()
  })

  it('沒有暫存密碼（重新整理後）時顯示目前密碼欄', async () => {
    meApi.changePassword.mockResolvedValue({ token: 'new-token' })
    renderWithStore(<ChangePasswordScreen />, AUTH)
    fill('New-pass-123', 'New-pass-123', 'old-pass-1')
    submit()
    await waitFor(() => expect(meApi.changePassword).toHaveBeenCalledWith({ currentPassword: 'old-pass-1', newPassword: 'New-pass-123' }))
  })

  it.each([
    ['new-pass-123', 'new-pass-123', '新密碼至少 10 碼，需含大小寫英文與數字'],
    ['New-pass-1', 'New-pass-2', '兩次輸入的密碼不一致'],
  ])('新密碼 %s / %s 不送出', (next, confirm, message) => {
    renderWithStore(<ChangePasswordScreen />, AUTH)
    fill(next, confirm, 'old-pass-1')
    submit()
    expect(screen.getByRole('alert')).toHaveTextContent(message)
    expect(meApi.changePassword).not.toHaveBeenCalled()
  })

  it('登出時清除暫存密碼', () => {
    holdPassword('Initial-pass-1')
    const store = renderWithStore(<ChangePasswordScreen />, AUTH)
    store.dispatch(signOut())
    expect(heldPassword()).toBeNull()
  })
})
