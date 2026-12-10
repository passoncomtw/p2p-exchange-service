import { configureStore } from '@reduxjs/toolkit'
import createSagaMiddleware from 'redux-saga'
import { Provider } from 'react-redux'
import { MemoryRouter, Route, Routes } from 'react-router'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import 'src/i18n'
import { loginApi, meApi } from 'src/apis/auth'
import authReducer from 'src/slices/authSlice'
import notificationReducer from 'console-web/slices/notificationSlice'
import rootSaga from 'src/sagas/rootSaga'
import ProtectedRoute from 'src/components/ProtectedRoute'
import LoginScreen from 'src/screens/LoginScreen'

vi.mock('src/apis/auth', () => ({
  loginApi: vi.fn(),
  meApi: { profile: vi.fn() },
}))

const ME = { id: 7, name: '範例商行', loginEmail: 'owner@example.com' }
const ACTIVE = { status: 'active', mustChangePassword: false, totpBound: true }
const PENDING = { status: 'pending', mustChangePassword: true, totpBound: false }
const LOGIN_HEADING = '商家登入'

const renderAt = (path, auth) => {
  const sagaMiddleware = createSagaMiddleware()
  const store = configureStore({
    reducer: { auth: authReducer, notification: notificationReducer },
    preloadedState: {
      auth: {
        isAuth: false, token: null, email: null, merchantId: null, name: null, status: null,
        mustChangePassword: false, totpBound: false, submitting: false, ...auth,
      },
    },
    middleware: (getDefault) => getDefault().concat(sagaMiddleware),
  })
  sagaMiddleware.run(rootSaga)
  render(
    <Provider store={store}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/login" element={<LoginScreen />} />
          <Route path="/" element={<ProtectedRoute><div>protected-home</div></ProtectedRoute>} />
        </Routes>
      </MemoryRouter>
    </Provider>,
  )
  return store
}

const signedIn = (progress) => ({ isAuth: true, token: 'token-1', email: ME.loginEmail, ...progress })

const fillLogin = (email, password, code) => {
  fireEvent.change(screen.getByLabelText('商家帳號'), { target: { value: email } })
  fireEvent.change(screen.getByLabelText('密碼'), { target: { value: password } })
  fireEvent.change(screen.getByLabelText('二次驗證碼'), { target: { value: code } })
  fireEvent.click(screen.getByRole('button', { name: '登入' }))
}

describe('商家登入與導頁', () => {
  afterEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
  })

  it('未登入時導向登入頁', async () => {
    renderAt('/', {})
    expect(await screen.findByRole('heading', { name: LOGIN_HEADING })).toBeInTheDocument()
    expect(meApi.profile).not.toHaveBeenCalled()
  })

  it('已啟用的商家進入首頁', async () => {
    meApi.profile.mockResolvedValue({ ...ME, ...ACTIVE })
    renderAt('/', signedIn(ACTIVE))
    expect(await screen.findByText('protected-home')).toBeInTheDocument()
  })

  it('尚未啟用的商家登出並提示一次', async () => {
    meApi.profile.mockResolvedValue({ ...ME, ...PENDING })
    const store = renderAt('/', signedIn(ACTIVE))
    expect(await screen.findByRole('heading', { name: LOGIN_HEADING })).toBeInTheDocument()
    await waitFor(() => expect(store.getState().notification.queue).toHaveLength(1))
    expect(store.getState().notification.queue[0].message).toBe('帳號尚未啟用，請聯繫平台客服')
    expect(store.getState().auth.token).toBeNull()
  })

  it.each([
    ['owner', 'pw', '123456', '請輸入商家帳號（Email）'],
    ['owner@example.com', '', '123456', '請輸入密碼'],
    ['owner@example.com', 'pw', '12345', '請輸入 6 位數二次驗證碼'],
  ])('欄位不完整時不送出（%s / %s / %s）', (email, password, code, message) => {
    renderAt('/login', {})
    fillLogin(email, password, code)
    expect(screen.getByRole('alert')).toHaveTextContent(message)
    expect(loginApi).not.toHaveBeenCalled()
  })

  it('欄位完整時帶驗證碼登入', async () => {
    loginApi.mockResolvedValue({ token: 'token-2', ...ACTIVE })
    meApi.profile.mockResolvedValue({ ...ME, ...ACTIVE })
    renderAt('/login', {})
    fillLogin('owner@example.com', 'pw', '123456')
    expect(await screen.findByText('protected-home')).toBeInTheDocument()
    expect(loginApi.mock.calls[0][0]).toEqual({ email: 'owner@example.com', password: 'pw', code: '123456' })
  })
})
