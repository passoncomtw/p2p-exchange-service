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
  afterEach(() => vi.clearAllMocks())

  const fill = (current, next, confirm) => {
    fireEvent.change(screen.getByLabelText('目前密碼'), { target: { value: current } })
    fireEvent.change(screen.getByLabelText('新密碼'), { target: { value: next } })
    fireEvent.change(screen.getByLabelText('再次輸入新密碼'), { target: { value: confirm } })
  }

  it('顯示使用預設或臨時密碼的提示，送出時呼叫原本的改密碼 API 並改用新 token', async () => {
    meApi.changePassword.mockResolvedValue({ token: 'new-token' })
    const store = renderWithStore(<ChangePasswordScreen />, { isAuth: true, token: 'old', username: 'admin001', mustChangePassword: true })
    expect(screen.getByRole('status')).toHaveTextContent('admin001 正在使用預設或臨時密碼，請先設定新密碼。')
    fill('old-pass-1', 'new-pass-12', 'new-pass-12')
    fireEvent.click(screen.getByRole('button', { name: '更新密碼並進入後台' }))
    await waitFor(() => expect(meApi.changePassword).toHaveBeenCalledWith({ currentPassword: 'old-pass-1', newPassword: 'new-pass-12' }))
    await waitFor(() => expect(store.getState().auth.token).toBe('new-token'))
    expect(store.getState().auth.mustChangePassword).toBe(false)
  })

  it('兩次新密碼不一致時不送出', () => {
    renderWithStore(<ChangePasswordScreen />, { isAuth: true, token: 'old', username: 'admin001', mustChangePassword: true })
    fill('old-pass-1', 'new-pass-12', 'new-pass-13')
    fireEvent.click(screen.getByRole('button', { name: '更新密碼並進入後台' }))
    expect(screen.getByRole('alert')).toHaveTextContent('兩次輸入的新密碼不一致')
    expect(meApi.changePassword).not.toHaveBeenCalled()
  })
})
