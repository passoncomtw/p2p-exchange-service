import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Navigate } from 'react-router'
import { useTranslation } from 'react-i18next'
import { tokens } from 'src/theme/tokens'
import { selectIsAuthenticated, signIn } from 'src/slices/authSlice'
import { isTotpCode } from 'src/utils/totp'
import { AuthCard, AuthError, AuthField, AuthNote, AuthSubmit } from 'console-web/components/AuthCard'

// 驗證碼可留空（尚未綁定二次驗證的帳號）；後端要求時會回 40111 並提示輸入
const findFormError = ({ email, password, code }) => {
  if (!email) return 'emailRequired'
  if (!password) return 'passwordRequired'
  if (code && !isTotpCode(code)) return 'codeInvalid'
  return ''
}

const LoginScreen = () => {
  const dispatch = useDispatch()
  const { t } = useTranslation()
  const isAuthenticated = useSelector(selectIsAuthenticated)
  const { submitting, totpRequired } = useSelector((state) => state.auth)
  const [form, setForm] = useState({ email: '', password: '', code: '' })
  const [error, setError] = useState('')

  if (isAuthenticated) return <Navigate to="/" replace />

  const handleSubmit = (event) => {
    event.preventDefault()
    if (submitting) return
    const values = { email: form.email.trim(), password: form.password, code: form.code.trim() }
    const formError = findFormError(values)
    setError(formError)
    if (formError) return
    dispatch(signIn(values))
  }

  const bind = (field) => ({
    value: form[field],
    onChange: (event) => {
      setForm({ ...form, [field]: event.target.value })
      setError('')
    },
  })

  return (
    <AuthCard
      background={tokens.textPrimary}
      eyebrow={t('login.eyebrow')}
      title={t('login.title')}
      description={t('login.description')}
      onSubmit={handleSubmit}
    >
      <AuthField id="login-email" label={t('login.emailLabel')} placeholder="name@company.com" inputMode="email" autoComplete="username" {...bind('email')} />
      <AuthField id="login-password" label={t('login.passwordLabel')} type="password" autoComplete="current-password" {...bind('password')} />
      <AuthField
        id="login-otp"
        label={t('login.otpLabel')}
        placeholder={t('login.otpPlaceholder')}
        inputMode="numeric"
        autoComplete="one-time-code"
        autoFocus={totpRequired}
        {...bind('code')}
      />
      <AuthError>{error ? t(`login.${error}`) : totpRequired && t('login.otpRequired')}</AuthError>
      <AuthSubmit disabled={submitting}>{t('login.submit')}</AuthSubmit>
      <AuthNote>{t('login.note')}</AuthNote>
    </AuthCard>
  )
}

export default LoginScreen
