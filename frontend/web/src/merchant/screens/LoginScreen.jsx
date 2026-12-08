import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Navigate } from 'react-router'
import { tokens } from 'src/theme/tokens'
import { signIn } from 'src/merchant/authSlice'
import { AuthCard, AuthError, AuthField, AuthNote, AuthSubmit } from 'src/components/AuthCard'

const findFormError = (username, password) => {
  if (!username) return '請輸入商家帳號（Email）'
  if (!password) return '請輸入密碼'
  return ''
}

const LoginScreen = () => {
  const dispatch = useDispatch()
  const { isAuth, submitting } = useSelector((state) => state.auth)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')

  if (isAuth) return <Navigate to="/" replace />

  const handleSubmit = (event) => {
    event.preventDefault()
    if (submitting) return
    const formError = findFormError(username, password)
    setError(formError)
    if (formError) return
    dispatch(signIn({ username: username.trim(), password }))
  }

  const bind = (setValue) => (event) => {
    setValue(event.target.value)
    setError('')
  }

  return (
    <AuthCard
      background={tokens.textPrimary}
      eyebrow="商家管理後台"
      title="商家登入"
      description="登入後管理掛單、放行訂單與錢包。"
      onSubmit={handleSubmit}
    >
      <AuthField id="login-username" label="商家帳號" placeholder="name@company.com" inputMode="email" autoComplete="username" value={username} onChange={bind(setUsername)} />
      <AuthField id="login-password" label="密碼" type="password" autoComplete="current-password" value={password} onChange={bind(setPassword)} />
      <AuthField id="login-otp" label="二次驗證碼" placeholder="尚未開放（示意）" disabled />
      <AuthError>{error}</AuthError>
      <AuthSubmit disabled={submitting}>登入</AuthSubmit>
      <AuthNote>商家帳號由平台營運審核後開通。忘記密碼請聯繫平台客服。</AuthNote>
    </AuthCard>
  )
}

export default LoginScreen
