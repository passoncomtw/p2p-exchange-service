import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Navigate } from 'react-router'
import { useTranslation } from 'react-i18next'
import { tokens } from 'src/theme/tokens'
import { selectIsAuthenticated, signIn } from 'src/slices/authSlice'
import { AuthCard, AuthError, AuthField, AuthNote, AuthSubmit } from 'console-web/components/AuthCard'

const EMAIL_PATTERN = /^[^@\s]+@[^@\s]+\.[^@\s]+$/
const CODE_LENGTH = 6
// 驗證碼可留空（尚未綁定二次驗證的帳號）；後端要求時會回 40111 並提示輸入
// 設計稿輸入框為 46px 加上下框線
const inputSx = { height: 48, fontSize: 16, '& input': { px: '12px' } }

const findFormError = ({ email, password, code }) => {
  if (!EMAIL_PATTERN.test(email)) return 'emailRequired'
  if (!password) return 'passwordRequired'
  if (code && code.length !== CODE_LENGTH) return 'codeInvalid'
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
    const values = { email: form.email.trim(), password: form.password, code: form.code }
    const formError = findFormError(values)
    setError(formError)
    if (formError) return
    dispatch(signIn(values))
  }

  const bind = (field) => ({
    value: form[field],
    onChange: (event) => {
      const { value } = event.target
      setForm({ ...form, [field]: field === 'code' ? value.replace(/\D/g, '').slice(0, CODE_LENGTH) : value })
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
      <AuthField id="login-email" sx={inputSx} label={t('login.emailLabel')} placeholder="name@company.com" inputMode="email" autoComplete="username" {...bind('email')} />
      <AuthField id="login-password" sx={inputSx} label={t('login.passwordLabel')} type="password" autoComplete="current-password" {...bind('password')} />
      <AuthField
        id="login-otp"
        sx={inputSx}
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
