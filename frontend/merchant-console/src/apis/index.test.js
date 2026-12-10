import { AxiosError } from 'axios'
import server, { SETUP_REQUIRED_CODE, setSetupRequiredHandler, setUnauthorizedHandler } from 'src/apis/index'
import { requestTracker } from 'console-web/apis/requestTracker'
import { TOKEN_KEY } from 'src/slices/authSlice'

const LOGIN_PATH = '/merchant/auth/login'
const ORDERS_PATH = '/merchant/orders'
const WITHDRAW_PATH = '/merchant/wallets/crypto/withdraw'

const rejectWith = (status, data = {}) => (config) =>
  Promise.reject(new AxiosError(`status ${status}`, 'ERR_BAD_REQUEST', config, null, { status, config, data, headers: {} }))

describe('apis/index 401 攔截（登出）', () => {
  const originalAdapter = server.defaults.adapter
  let handler

  beforeEach(() => {
    localStorage.setItem(TOKEN_KEY, 'valid-token')
    handler = vi.fn()
    setUnauthorizedHandler(handler)
  })

  afterEach(() => {
    server.defaults.adapter = originalAdapter
    setUnauthorizedHandler(null)
    localStorage.clear()
  })

  it('商家 API 回 401（失效或停權）時呼叫 handler 並 reject', async () => {
    let sentAuthorization
    server.defaults.adapter = (config) => {
      sentAuthorization = config.headers.Authorization
      return rejectWith(401)(config)
    }

    await expect(server.get(ORDERS_PATH)).rejects.toMatchObject({ response: { status: 401 } })
    expect(sentAuthorization).toBe('Bearer valid-token')
    expect(handler).toHaveBeenCalledTimes(1)
    expect(requestTracker.hasPending()).toBe(false)
  })

  it('登入 API 回 401（密碼錯誤或須輸入驗證碼）時不呼叫 handler', async () => {
    server.defaults.adapter = rejectWith(401, { code: 40111 })

    await expect(server.post(LOGIN_PATH, { email: 'a@b.c', password: 'x' })).rejects.toBeInstanceOf(AxiosError)
    expect(handler).not.toHaveBeenCalled()
  })

  it('請求送出後 token 已更換（例如改密碼換發）時不呼叫 handler', async () => {
    server.defaults.adapter = (config) => {
      localStorage.setItem(TOKEN_KEY, 'renewed-token')
      return rejectWith(401)(config)
    }

    await expect(server.get(ORDERS_PATH)).rejects.toBeInstanceOf(AxiosError)
    expect(handler).not.toHaveBeenCalled()
  })

  it.each([
    [400, '驗證碼錯誤'],
    [429, '失敗次數過多'],
  ])('提領回 %i（%s）時不登出', async (status, message) => {
    server.defaults.adapter = rejectWith(status, { code: status, message })

    await expect(server.post(WITHDRAW_PATH, { toAddress: 'T', amount: '10', totpCode: '000000' }))
      .rejects.toMatchObject({ response: { status } })
    expect(handler).not.toHaveBeenCalled()
  })
})

describe('apis/index 403 code 40302 攔截（導向首次設定）', () => {
  const originalAdapter = server.defaults.adapter
  let handler

  beforeEach(() => {
    localStorage.setItem(TOKEN_KEY, 'valid-token')
    handler = vi.fn()
    setSetupRequiredHandler(handler)
  })

  afterEach(() => {
    server.defaults.adapter = originalAdapter
    setSetupRequiredHandler(null)
    localStorage.clear()
  })

  it('code 40302 呼叫 handler', async () => {
    server.defaults.adapter = rejectWith(403, { code: SETUP_REQUIRED_CODE })

    await expect(server.get(ORDERS_PATH)).rejects.toMatchObject({ response: { status: 403 } })
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('其他 403（例如不是本人的訂單）不呼叫 handler', async () => {
    server.defaults.adapter = rejectWith(403, { code: 403 })

    await expect(server.put('/merchant/orders/1/confirm')).rejects.toMatchObject({ response: { status: 403 } })
    expect(handler).not.toHaveBeenCalled()
  })

  it.each([400, 401, 500])('狀態碼 %i 不呼叫 handler', async (status) => {
    server.defaults.adapter = rejectWith(status, { code: SETUP_REQUIRED_CODE })

    await expect(server.get(ORDERS_PATH)).rejects.toMatchObject({ response: { status } })
    expect(handler).not.toHaveBeenCalled()
  })
})
