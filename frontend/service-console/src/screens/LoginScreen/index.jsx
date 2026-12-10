import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Navigate } from 'react-router'
import { useTranslation } from 'react-i18next'
import { selectIsAuthenticated, signIn } from 'src/slices/authSlice'
import { tokens } from 'src/theme/tokens'
import { AuthCard, AuthError, AuthField, AuthNote, AuthSubmit } from 'console-web/components/AuthCard'

const findFormError = (username, password) => {
  if (!username) return 'usernameRequired'
  if (!password) return 'passwordRequired'
  return null
}

const LoginScreen = () => {
  const dispatch = useDispatch()
  const { t } = useTranslation()
  const isAuthenticated = useSelector(selectIsAuthenticated)

  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [errorKey, setErrorKey] = useState(null)

  if (isAuthenticated) return <Navigate to="/" replace />

  const handleSubmit = (e) => {
    e.preventDefault()
    const error = findFormError(username, password)
    setErrorKey(error)
    if (error) return
    dispatch(signIn({ username, password }))
  }

  const bind = (setValue) => (e) => {
    setValue(e.target.value)
    setErrorKey(null)
  }

  return (
    <AuthCard
      background={tokens.primaryDeep}
      eyebrow={t('login.eyebrow')}
      title={t('login.title')}
      description={t('login.description')}
      onSubmit={handleSubmit}
    >
      <AuthField id="login-username" label={t('login.usernameLabel')} placeholder="admin" autoComplete="username" value={username} onChange={bind(setUsername)} />
      <AuthField id="login-password" label={t('login.passwordLabel')} type="password" autoComplete="current-password" value={password} onChange={bind(setPassword)} />
      <AuthError>{errorKey && t(`login.${errorKey}`)}</AuthError>
      <AuthSubmit>{t('login.submit')}</AuthSubmit>
      <AuthNote>{t('login.note')}</AuthNote>
    </AuthCard>
  )
}

export default LoginScreen
