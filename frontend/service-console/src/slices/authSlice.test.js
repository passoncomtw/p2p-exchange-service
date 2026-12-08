import authReducer, { selectIsAuthenticated, signInError, signInSuccess } from 'src/slices/authSlice'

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
})
