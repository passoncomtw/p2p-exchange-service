import { AxiosError } from 'axios'
import server from 'src/apis/index'
import store, { persistor } from 'src/store/index'
import { selectNeedsSetup, signInSuccess, signOut, TOKEN_KEY } from 'src/slices/authSlice'
import { popNotification } from 'console-web/slices/notificationSlice'
import i18n from 'src/i18n'

const rejectWith = (status, data = {}) => (config) =>
  Promise.reject(new AxiosError(`status ${status}`, 'ERR_BAD_REQUEST', config, null, { status, config, data, headers: {} }))

const waitForRehydrate = () =>
  new Promise((resolve) => {
    if (persistor.getState().bootstrapped) return resolve()
    const unsubscribe = persistor.subscribe(() => {
      if (!persistor.getState().bootstrapped) return
      unsubscribe()
      resolve()
    })
  })

const ACTIVE_LOGIN = { token: 'valid-token', email: 'owner@example.com', status: 'active', mustChangePassword: false, totpBound: true }

describe('store 對商家 API 錯誤的全域處理', () => {
  const originalAdapter = server.defaults.adapter

  beforeAll(waitForRehydrate)

  beforeEach(() => {
    store.dispatch(signOut())
    while (store.getState().notification.queue.length > 0) store.dispatch(popNotification())
    store.dispatch(signInSuccess(ACTIVE_LOGIN))
  })

  afterEach(() => {
    server.defaults.adapter = originalAdapter
    localStorage.clear()
  })

  it('並行多個 401 只登出一次並推送一則通知', async () => {
    server.defaults.adapter = rejectWith(401)
    const dispatchSpy = vi.spyOn(store, 'dispatch')

    await Promise.allSettled([server.get('/merchant/orders'), server.get('/merchant/listings'), server.get('/merchant/wallets')])

    expect(dispatchSpy.mock.calls.filter(([action]) => action?.type === signOut.type)).toHaveLength(1)
    dispatchSpy.mockRestore()
    const { auth, notification } = store.getState()
    expect(auth.isAuth).toBe(false)
    expect(localStorage.getItem(TOKEN_KEY)).toBeNull()
    expect(notification.queue).toEqual([expect.objectContaining({ type: 'warning', message: i18n.t('login.sessionExpired') })])
  })

  it('403 code 40302 轉為須完成首次設定，不登出', async () => {
    server.defaults.adapter = rejectWith(403, { code: 40302 })

    await expect(server.get('/merchant/wallets')).rejects.toBeInstanceOf(AxiosError)

    expect(store.getState().auth.isAuth).toBe(true)
    expect(selectNeedsSetup(store.getState())).toBe(true)
  })

  it('提領驗證碼錯誤（400）與鎖定（429）不登出也不轉為須設定', async () => {
    server.defaults.adapter = rejectWith(400, { code: 400, message: '驗證碼錯誤' })
    await expect(server.post('/merchant/wallets/crypto/withdraw', {})).rejects.toBeInstanceOf(AxiosError)
    server.defaults.adapter = rejectWith(429, { code: 429, message: '失敗次數過多' })
    await expect(server.post('/merchant/wallets/crypto/withdraw', {})).rejects.toBeInstanceOf(AxiosError)

    expect(store.getState().auth.isAuth).toBe(true)
    expect(selectNeedsSetup(store.getState())).toBe(false)
    expect(localStorage.getItem(TOKEN_KEY)).toBe('valid-token')
  })
})
