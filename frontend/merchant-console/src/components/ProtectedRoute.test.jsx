import { configureStore } from '@reduxjs/toolkit'
import createSagaMiddleware from 'redux-saga'
import { Provider } from 'react-redux'
import { MemoryRouter, Route, Routes } from 'react-router'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import 'src/i18n'
import { meApi } from 'src/apis/auth'
import authReducer, { TOKEN_KEY } from 'src/slices/authSlice'
import notificationReducer from 'console-web/slices/notificationSlice'
import rootSaga from 'src/sagas/rootSaga'
import ProtectedRoute, { SETUP_PATH } from 'src/components/ProtectedRoute'
import LoginScreen from 'src/screens/LoginScreen'
import SetupScreen from 'src/screens/SetupScreen'

vi.mock('src/apis/auth', () => ({
  loginApi: vi.fn(),
  meApi: { profile: vi.fn(), changePassword: vi.fn(), setupTotp: vi.fn(), confirmTotp: vi.fn() },
}))

const ME = { id: 7, name: '範例商行', loginEmail: 'owner@example.com' }
const ACTIVE = { status: 'active', mustChangePassword: false, totpBound: true }
const NEEDS_PASSWORD = { status: 'pending', mustChangePassword: true, totpBound: false }
const NEEDS_TOTP = { status: 'pending', mustChangePassword: false, totpBound: false }

const LOGIN_HEADING = '商家登入'
const PASSWORD_HEADING = '修改初始密碼'
const TOTP_HEADING = '綁定二次驗證'

const renderAt = (path, auth) => {
  const sagaMiddleware = createSagaMiddleware()
  const store = configureStore({
    reducer: { auth: authReducer, notification: notificationReducer },
    preloadedState: {
      auth: {
        isAuth: false, token: null, email: null, merchantId: null, name: null, status: null,
        mustChangePassword: false, totpBound: false, submitting: false, totpRequired: false, ...auth,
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
          <Route path={SETUP_PATH} element={<ProtectedRoute forSetup><SetupScreen /></ProtectedRoute>} />
          <Route path="/" element={<ProtectedRoute><div>protected-home</div></ProtectedRoute>} />
        </Routes>
      </MemoryRouter>
    </Provider>,
  )
  return store
}

const signedIn = (progress) => ({ isAuth: true, token: 'token-1', email: ME.loginEmail, ...progress })

describe('商家登入與首次設定導頁', () => {
  afterEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
  })

  it.each(['/', SETUP_PATH])('未登入時 %s 導向登入頁', async (path) => {
    renderAt(path, {})
    expect(await screen.findByRole('heading', { name: LOGIN_HEADING })).toBeInTheDocument()
    expect(meApi.profile).not.toHaveBeenCalled()
  })

  it('已完成設定（active）進入首頁；進入設定頁會導回首頁', async () => {
    meApi.profile.mockResolvedValue({ ...ME, ...ACTIVE })
    renderAt(SETUP_PATH, signedIn(ACTIVE))
    expect(await screen.findByText('protected-home')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: TOTP_HEADING })).not.toBeInTheDocument()
  })

  it('須改密碼時首頁導向設定頁的改密碼步驟', async () => {
    meApi.profile.mockResolvedValue({ ...ME, ...NEEDS_PASSWORD })
    renderAt('/', signedIn(NEEDS_PASSWORD))
    expect(await screen.findByRole('heading', { name: PASSWORD_HEADING })).toBeInTheDocument()
    expect(screen.queryByText('protected-home')).not.toBeInTheDocument()
  })

  it('已改密碼但尚未綁定二次驗證時導向綁定步驟', async () => {
    meApi.profile.mockResolvedValue({ ...ME, ...NEEDS_TOTP })
    renderAt('/', signedIn(NEEDS_TOTP))
    expect(await screen.findByRole('heading', { name: TOTP_HEADING })).toBeInTheDocument()
  })

  it('保存的狀態為 active，但後端已改為待啟用（例如營運重設密碼）時導向設定頁', async () => {
    meApi.profile.mockResolvedValue({ ...ME, ...NEEDS_PASSWORD })
    renderAt('/', signedIn(ACTIVE))
    expect(await screen.findByRole('heading', { name: PASSWORD_HEADING })).toBeInTheDocument()
  })

  it('改密碼成功後改用新 token 並進入綁定步驟', async () => {
    meApi.profile.mockResolvedValue({ ...ME, ...NEEDS_PASSWORD })
    meApi.changePassword.mockResolvedValue({ token: 'token-2', ...NEEDS_TOTP })
    const store = renderAt(SETUP_PATH, signedIn(NEEDS_PASSWORD))

    await screen.findByRole('heading', { name: PASSWORD_HEADING })
    fireEvent.change(screen.getByLabelText('目前密碼（初始密碼）'), { target: { value: 'Initial-pass1' } })
    fireEvent.change(screen.getByLabelText('新密碼'), { target: { value: 'n3w-Passw0rd' } })
    fireEvent.change(screen.getByLabelText('再次輸入新密碼'), { target: { value: 'n3w-Passw0rd' } })
    fireEvent.click(screen.getByRole('button', { name: '修改密碼' }))

    expect(await screen.findByRole('heading', { name: TOTP_HEADING })).toBeInTheDocument()
    expect(meApi.changePassword).toHaveBeenCalledWith({ currentPassword: 'Initial-pass1', newPassword: 'n3w-Passw0rd' })
    expect(store.getState().auth.token).toBe('token-2')
    expect(localStorage.getItem(TOKEN_KEY)).toBe('token-2')
  })

  it('二次驗證金鑰只顯示在畫面，不寫入 store 或 localStorage；綁定成功後進入首頁', async () => {
    const secret = 'JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP'
    meApi.profile.mockResolvedValue({ ...ME, ...NEEDS_TOTP })
    meApi.setupTotp.mockResolvedValue({ secret, otpauthUri: `otpauth://totp/P2P:owner@example.com?secret=${secret}` })
    meApi.confirmTotp.mockResolvedValue({ token: 'token-3', ...ACTIVE })
    const store = renderAt(SETUP_PATH, signedIn(NEEDS_TOTP))

    fireEvent.click(await screen.findByRole('button', { name: '產生金鑰' }))
    expect(await screen.findByText(secret)).toBeInTheDocument()
    expect(JSON.stringify(store.getState())).not.toContain(secret)
    expect(Object.values(localStorage).join('\n')).not.toContain(secret)

    fireEvent.change(screen.getByLabelText('6 位數驗證碼'), { target: { value: '123456' } })
    fireEvent.click(screen.getByRole('button', { name: '完成綁定' }))

    expect(await screen.findByText('protected-home')).toBeInTheDocument()
    expect(meApi.confirmTotp).toHaveBeenCalledWith('123456')
    await waitFor(() => expect(localStorage.getItem(TOKEN_KEY)).toBe('token-3'))
    expect(JSON.stringify(store.getState())).not.toContain(secret)
  })
})
