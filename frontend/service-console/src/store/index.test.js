import { AxiosError } from 'axios'
import server from 'src/apis/index'
import store, { persistor } from 'src/store/index'
import { signInSuccess, signOut } from 'src/slices/authSlice'
import { popNotification } from 'console-web/slices/notificationSlice'
import i18n from 'src/i18n'

const reject401 = (config) =>
  Promise.reject(new AxiosError('Unauthorized', 'ERR_BAD_REQUEST', config, null, { status: 401, config, data: {}, headers: {} }))

const waitForRehydrate = () =>
  new Promise((resolve) => {
    if (persistor.getState().bootstrapped) return resolve()
    const unsubscribe = persistor.subscribe(() => {
      if (!persistor.getState().bootstrapped) return
      unsubscribe()
      resolve()
    })
  })

const countDispatched = (dispatchSpy, type) =>
  dispatchSpy.mock.calls.filter(([action]) => action?.type === type).length

describe('store 401 登出處理', () => {
  const originalAdapter = server.defaults.adapter
  let dispatchSpy

  beforeAll(waitForRehydrate)

  beforeEach(() => {
    store.dispatch(signOut())
    while (store.getState().notification.queue.length > 0) store.dispatch(popNotification())
    server.defaults.adapter = reject401
    dispatchSpy = vi.spyOn(store, 'dispatch')
  })

  afterEach(() => {
    dispatchSpy.mockRestore()
    server.defaults.adapter = originalAdapter
    localStorage.clear()
  })

  it('並行 3 個 401 只登出一次並只推送一則通知', async () => {
    store.dispatch(signInSuccess({ token: 'valid-token', username: 'admin' }))

    const results = await Promise.allSettled([
      server.get('/backend/orders'),
      server.get('/backend/listings'),
      server.get('/backend/members'),
    ])

    expect(results.every(({ status }) => status === 'rejected')).toBe(true)
    expect(countDispatched(dispatchSpy, signOut.type)).toBe(1)
    const { auth, notification } = store.getState()
    expect(auth.isAuth).toBe(false)
    expect(auth.token).toBeNull()
    expect(localStorage.getItem('token')).toBeNull()
    expect(notification.queue).toHaveLength(1)
    expect(notification.queue[0]).toMatchObject({ type: 'warning', message: i18n.t('login.sessionExpired') })
  })

  it('已是未登入狀態時收到 401 不再登出也不推送通知', async () => {
    localStorage.setItem('token', 'stale-token')

    await expect(server.get('/backend/orders')).rejects.toBeInstanceOf(AxiosError)

    expect(countDispatched(dispatchSpy, signOut.type)).toBe(0)
    expect(store.getState().notification.queue).toHaveLength(0)
  })

  it('登入失敗的 401 不觸發登出通知', async () => {
    await expect(server.post('/backend/auth/login', { username: 'admin', password: 'wrong' })).rejects.toBeInstanceOf(AxiosError)

    expect(countDispatched(dispatchSpy, signOut.type)).toBe(0)
    expect(store.getState().notification.queue).toHaveLength(0)
  })
})
