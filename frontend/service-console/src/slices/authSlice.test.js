import authReducer, {
  passwordChangeRequired, passwordChanged, profileLoaded, selectIsAuthenticated, signInError, signInSuccess, signOut,
} from 'src/slices/authSlice'

const withAuth = (auth) => ({ auth })

describe('authSlice', () => {
  afterEach(() => localStorage.clear())

  it.each([
    [{ isAuth: true, token: 'x' }, true],
    [{ isAuth: true, token: null }, false],
    [{ isAuth: true, token: '' }, false],
    [{ isAuth: false, token: 'x' }, false],
    [{ isAuth: false, token: null }, false],
  ])('selectIsAuthenticated(%o) 為 %s', (auth, expected) => {
    expect(selectIsAuthenticated(withAuth(auth))).toBe(expected)
  })

  it('signInError 清除 localStorage 中的 token', () => {
    const signedIn = authReducer(undefined, signInSuccess({ token: 'old-token', username: 'admin' }))
    expect(localStorage.getItem('token')).toBe('old-token')

    const failed = authReducer(signedIn, signInError('Login failed'))

    expect(failed).toMatchObject({ isAuth: false, token: null, error: 'Login failed' })
    expect(localStorage.getItem('token')).toBeNull()
  })

  it('signInSuccess 帶入 mustChangePassword 並清除前一位管理員的角色', () => {
    const previous = authReducer(undefined, profileLoaded({ id: 1, username: 'a', name: 'A', role: 'super', mustChangePassword: false }))

    const next = authReducer(previous, signInSuccess({ token: 't', username: 'b', mustChangePassword: true }))

    expect(next).toMatchObject({ isAuth: true, token: 't', username: 'b', role: null, adminId: null, mustChangePassword: true })
  })

  it('passwordChanged 改用新 token 並解除須改密碼', () => {
    const pending = authReducer(undefined, signInSuccess({ token: 'old-token', username: 'a', mustChangePassword: true }))

    const changed = authReducer(pending, passwordChanged({ token: 'new-token' }))

    expect(changed).toMatchObject({ token: 'new-token', mustChangePassword: false })
    expect(localStorage.getItem('token')).toBe('new-token')
  })

  it('passwordChangeRequired 標記須改密碼；signOut 清除角色', () => {
    const loaded = authReducer(undefined, profileLoaded({ id: 2, username: 'cs', name: 'CS', role: 'cs', mustChangePassword: false }))

    expect(authReducer(loaded, passwordChangeRequired()).mustChangePassword).toBe(true)
    expect(authReducer(loaded, signOut())).toMatchObject({ role: null, adminId: null, name: null, mustChangePassword: false })
  })
})
