import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { meApi } from 'src/apis/auth'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/index'
import { AuthCard, AuthError, AuthField, AuthNote, AuthSubmit } from 'console-web/components/AuthCard'
import { signOut, tokenRenewed } from 'src/slices/authSlice'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'
import { findPasswordFormError } from 'console-web/utils/password'
import { isTotpCode } from 'src/utils/totp'

const PASSWORD_FIELDS = [
  { key: 'current', autoComplete: 'current-password' },
  { key: 'next', autoComplete: 'new-password' },
  { key: 'confirm', autoComplete: 'new-password' },
]

// 送出設定步驟：成功時改用後端換發的新 token；401 與 40302 由全域處理，其餘顯示後端訊息
const useSetupRequest = () => {
  const dispatch = useDispatch()
  const { t } = useTranslation()
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  const run = async (request, { renewToken = false } = {}) => {
    setSubmitting(true)
    setError('')
    try {
      const result = await request()
      if (renewToken) dispatch(tokenRenewed(result))
      return result
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) setError(apiErrorMessage(requestError, t('common.actionFailed')))
      return null
    } finally {
      setSubmitting(false)
    }
  }

  return { submitting, error, setError, run }
}

const SetupCard = ({ title, description, onSubmit, children }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const email = useSelector((state) => state.auth.email)

  return (
    <AuthCard
      background={tokens.textPrimary}
      eyebrow={t('setup.eyebrow', { email: email ?? '' })}
      title={title}
      description={description}
      onSubmit={onSubmit}
    >
      {children}
      <Button color="inherit" onClick={() => dispatch(signOut())}>{t('header.logout')}</Button>
    </AuthCard>
  )
}

const PasswordStep = () => {
  const { t } = useTranslation()
  const [form, setForm] = useState({ current: '', next: '', confirm: '' })
  const { submitting, error, setError, run } = useSetupRequest()

  const submit = (event) => {
    event.preventDefault()
    if (submitting) return
    const errorKey = findPasswordFormError(form)
    if (errorKey) {
      setError(t(`setup.password.error.${errorKey}`))
      return
    }
    run(() => meApi.changePassword({ currentPassword: form.current, newPassword: form.next }), { renewToken: true })
  }

  return (
    <SetupCard title={t('setup.password.title')} description={t('setup.password.description')} onSubmit={submit}>
      {PASSWORD_FIELDS.map(({ key, autoComplete }) => (
        <AuthField
          key={key}
          id={`setup-password-${key}`}
          label={t(`setup.password.${key}`)}
          type="password"
          autoComplete={autoComplete}
          value={form[key]}
          onChange={(e) => { setForm({ ...form, [key]: e.target.value }); setError('') }}
        />
      ))}
      <AuthNote>{t('setup.password.rule')}</AuthNote>
      <AuthError>{error}</AuthError>
      <AuthSubmit disabled={submitting}>{t('setup.password.submit')}</AuthSubmit>
    </SetupCard>
  )
}

const SecretValue = ({ label, value, testId }) => (
  <Box sx={{ p: '12px 14px', bgcolor: tokens.bgPage, borderRadius: '10px' }}>
    <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
    <Typography data-testid={testId} sx={{ fontSize: 14, wordBreak: 'break-all', ...monoSx }}>{value}</Typography>
  </Box>
)

// 金鑰只保存在此元件的狀態，不寫入 store 或任何儲存空間；離開頁面即消失，需要時重新產生
const TotpStep = () => {
  const { t } = useTranslation()
  const [setup, setSetup] = useState(null)
  const [code, setCode] = useState('')
  const { submitting, error, setError, run } = useSetupRequest()

  const generate = async () => {
    const result = await run(() => meApi.setupTotp())
    if (result) {
      setSetup({ secret: result.secret, otpauthUri: result.otpauthUri })
      setCode('')
    }
  }

  const submit = (event) => {
    event.preventDefault()
    if (submitting) return
    if (!setup) {
      generate()
      return
    }
    const value = code.trim()
    if (!isTotpCode(value)) {
      setError(t('setup.totp.codeInvalid'))
      return
    }
    run(() => meApi.confirmTotp(value), { renewToken: true })
  }

  return (
    <SetupCard title={t('setup.totp.title')} description={t('setup.totp.description')} onSubmit={submit}>
      {setup && (
        <>
          <SecretValue label={t('setup.totp.secret')} value={setup.secret} testId="totp-secret" />
          <SecretValue label={t('setup.totp.uri')} value={setup.otpauthUri} />
          <AuthNote>{t('setup.totp.secretNote')}</AuthNote>
          <AuthField
            id="setup-totp-code"
            label={t('setup.totp.code')}
            inputMode="numeric"
            autoComplete="one-time-code"
            value={code}
            onChange={(e) => { setCode(e.target.value); setError('') }}
          />
        </>
      )}
      <AuthError>{error}</AuthError>
      <AuthSubmit disabled={submitting}>{t(setup ? 'setup.totp.confirm' : 'setup.totp.generate')}</AuthSubmit>
      {setup && <Button color="inherit" disabled={submitting} onClick={generate}>{t('setup.totp.regenerate')}</Button>}
    </SetupCard>
  )
}

// 首次登入、被重設密碼或二次驗證後強制顯示；完成後 ProtectedRoute 會導回首頁
const SetupScreen = () => {
  const { t } = useTranslation()
  const { mustChangePassword, totpBound } = useSelector((state) => state.auth)

  if (mustChangePassword) return <PasswordStep />
  if (!totpBound) return <TotpStep />
  return (
    <SetupCard title={t('setup.waiting.title')} description={t('setup.waiting.description')} onSubmit={(e) => e.preventDefault()} />
  )
}

export default SetupScreen
