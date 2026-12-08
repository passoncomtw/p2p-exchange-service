import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Navigate } from 'react-router'
import { useTranslation } from 'react-i18next'
import { tokens } from 'src/theme/tokens'
import { signIn } from 'src/slices/authSlice'
import { AuthCard, AuthError, AuthField, AuthNote, AuthSubmit } from 'src/components/AuthCard'

const findFormError = (username, password) => {
  if (!username) return 'usernameRequired'
  if (!password) return 'passwordRequired'
  return ''
}

const LoginScreen = () => {
  const dispatch = useDispatch()
  const { t } = useTranslation()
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
      eyebrow={t('login.eyebrow')}
      title={t('login.title')}
      description={t('login.description')}
      onSubmit={handleSubmit}
    >
      <AuthField id="login-username" label={t('login.usernameLabel')} placeholder="name@company.com" inputMode="email" autoComplete="username" value={username} onChange={bind(setUsername)} />
      <AuthField id="login-password" label={t('login.passwordLabel')} type="password" autoComplete="current-password" value={password} onChange={bind(setPassword)} />
      <AuthField id="login-otp" label={t('login.otpLabel')} placeholder={t('login.otpPlaceholder')} disabled />
      <AuthError>{error && t(`login.${error}`)}</AuthError>
      <AuthSubmit disabled={submitting}>{t('login.submit')}</AuthSubmit>
      <AuthNote>{t('login.note')}</AuthNote>
    </AuthCard>
  )
}

export default LoginScreen
