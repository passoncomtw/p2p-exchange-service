import { AxiosError } from 'axios'
import server, { PASSWORD_CHANGE_REQUIRED_CODE, setForbiddenHandler, setUnauthorizedHandler } from 'src/apis/index'
import { requestTracker } from 'console-web/apis/requestTracker'

const LOGIN_PATH = '/backend/auth/login'
const ORDERS_PATH = '/backend/orders'

const rejectWithStatus = (status) => (config) =>
  Promise.reject(new AxiosError(`status ${status}`, 'ERR_BAD_REQUEST', config, null, { status, config, data: {}, headers: {} }))

const rejectWithoutResponse = (code) => (config) =>
  Promise.reject(new AxiosError(code, code, config, null))

describe('apis/index 401 攔截', () => {
  const originalAdapter = server.defaults.adapter
  let handler

  beforeEach(() => {
    localStorage.setItem('token', 'valid-token')
    handler = vi.fn()
    setUnauthorizedHandler(handler)
  })

  afterEach(() => {
    server.defaults.adapter = originalAdapter
    setUnauthorizedHandler(null)
    localStorage.clear()
  })

  it('一般 API 回 401 時呼叫 handler 一次並 reject', async () => {
    server.defaults.adapter = rejectWithStatus(401)

    await expect(server.get(ORDERS_PATH)).rejects.toMatchObject({ response: { status: 401 } })
    expect(handler).toHaveBeenCalledTimes(1)
    expect(requestTracker.hasPending()).toBe(false)
  })

  it('送出時帶的是目前 token 的 Authorization', async () => {
    let sentAuthorization
    server.defaults.adapter = (config) => {
      sentAuthorization = config.headers.Authorization
      return rejectWithStatus(401)(config)
    }

    await expect(server.get(ORDERS_PATH)).rejects.toBeInstanceOf(AxiosError)
    expect(sentAuthorization).toBe('Bearer valid-token')
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('登入 API 回 401 時不呼叫 handler', async () => {
    server.defaults.adapter = rejectWithStatus(401)

    await expect(server.post(LOGIN_PATH, { username: 'admin', password: 'wrong' })).rejects.toBeInstanceOf(AxiosError)
    expect(handler).not.toHaveBeenCalled()
  })

  it('登入 API 帶 query 回 401 時同樣不呼叫 handler', async () => {
    server.defaults.adapter = rejectWithStatus(401)

    await expect(server.post(`${LOGIN_PATH}?from=test`, {})).rejects.toBeInstanceOf(AxiosError)
    expect(handler).not.toHaveBeenCalled()
  })

  it('請求送出後 token 已更換時不呼叫 handler', async () => {
    server.defaults.adapter = (config) => {
      localStorage.setItem('token', 'new-token')
      return rejectWithStatus(401)(config)
    }

    await expect(server.get(ORDERS_PATH)).rejects.toBeInstanceOf(AxiosError)
    expect(handler).not.toHaveBeenCalled()
  })

  it('請求送出後 token 已被清除時不呼叫 handler', async () => {
    server.defaults.adapter = (config) => {
      localStorage.removeItem('token')
      return rejectWithStatus(401)(config)
    }

    await expect(server.get(ORDERS_PATH)).rejects.toBeInstanceOf(AxiosError)
    expect(handler).not.toHaveBeenCalled()
  })

  it('送出與目前皆無 token 時視為一致，仍呼叫 handler', async () => {
    localStorage.removeItem('token')
    server.defaults.adapter = rejectWithStatus(401)

    await expect(server.get(ORDERS_PATH)).rejects.toBeInstanceOf(AxiosError)
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it.each([400, 403, 500, 503])('狀態碼 %i 不呼叫 handler 且 reject', async (status) => {
    server.defaults.adapter = rejectWithStatus(status)

    await expect(server.get(ORDERS_PATH)).rejects.toMatchObject({ response: { status } })
    expect(handler).not.toHaveBeenCalled()
  })

  it.each(['ERR_NETWORK', 'ECONNABORTED'])('%s（網路錯誤或逾時）不呼叫 handler 且 reject', async (code) => {
    server.defaults.adapter = rejectWithoutResponse(code)

    await expect(server.get(ORDERS_PATH)).rejects.toMatchObject({ code })
    expect(handler).not.toHaveBeenCalled()
    expect(requestTracker.hasPending()).toBe(false)
  })

  it('handler 拋錯時仍以原始錯誤 reject', async () => {
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
    setUnauthorizedHandler(() => {
      throw new Error('handler failed')
    })
    server.defaults.adapter = rejectWithStatus(401)

    await expect(server.get(ORDERS_PATH)).rejects.toMatchObject({ response: { status: 401 } })
    expect(consoleError).toHaveBeenCalled()
    consoleError.mockRestore()
  })

  it('成功回應不呼叫 handler', async () => {
    server.defaults.adapter = (config) => Promise.resolve({ status: 200, data: {}, headers: {}, config })

    await expect(server.get(ORDERS_PATH)).resolves.toMatchObject({ status: 200 })
    expect(handler).not.toHaveBeenCalled()
  })
})

describe('apis/index 403 攔截', () => {
  const originalAdapter = server.defaults.adapter
  let handler

  const rejectForbidden = (code) => (config) =>
    Promise.reject(new AxiosError('status 403', 'ERR_BAD_REQUEST', config, null, { status: 403, config, data: { code }, headers: {} }))

  beforeEach(() => {
    localStorage.setItem('token', 'valid-token')
    handler = vi.fn()
    setForbiddenHandler(handler)
  })

  afterEach(() => {
    server.defaults.adapter = originalAdapter
    setForbiddenHandler(null)
    localStorage.clear()
  })

  it('code 40301 標示為須改密碼', async () => {
    server.defaults.adapter = rejectForbidden(PASSWORD_CHANGE_REQUIRED_CODE)

    await expect(server.get(ORDERS_PATH)).rejects.toMatchObject({ response: { status: 403 } })
    expect(handler).toHaveBeenCalledWith({ passwordChangeRequired: true })
  })

  it('其他 403 視為無權限', async () => {
    server.defaults.adapter = rejectForbidden(403)

    await expect(server.get(ORDERS_PATH)).rejects.toMatchObject({ response: { status: 403 } })
    expect(handler).toHaveBeenCalledWith({ passwordChangeRequired: false })
  })

  it.each([400, 401, 500])('狀態碼 %i 不呼叫 403 handler', async (status) => {
    server.defaults.adapter = rejectWithStatus(status)

    await expect(server.get(ORDERS_PATH)).rejects.toMatchObject({ response: { status } })
    expect(handler).not.toHaveBeenCalled()
  })
})
