import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { Button } from '@mui/material'
import { apiErrorMessage } from 'src/apis/errors'
import { AuthCard, AuthError, AuthField, AuthNote, AuthSubmit } from 'console-web/components/AuthCard'
import { useChangePassword } from 'src/hooks/useChangePassword'
import { signOut } from 'src/slices/authSlice'
import { tokens } from 'src/theme/tokens'
import { findPasswordFormError } from 'console-web/utils/password'

const EMPTY_FORM = { current: '', next: '', confirm: '' }

const FIELDS = [
  { key: 'current', autoComplete: 'current-password' },
  { key: 'next', autoComplete: 'new-password' },
  { key: 'confirm', autoComplete: 'new-password' },
]

// 首次登入或被重設密碼後強制顯示；完成後 ProtectedRoute 會導回首頁
const ChangePasswordScreen = () => {
  const dispatch = useDispatch()
  const { t } = useTranslation()
  const username = useSelector((state) => state.auth.username)
  const changePassword = useChangePassword()
  const [form, setForm] = useState(EMPTY_FORM)
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event) => {
    event.preventDefault()
    const errorKey = findPasswordFormError(form)
    if (errorKey) {
      setError(t(`me.password.${errorKey}`))
      return
    }
    setSubmitting(true)
    try {
      await changePassword(form)
    } catch (requestError) {
      setError(apiErrorMessage(requestError, t('common.loadFailed')))
      setSubmitting(false)
    }
  }

  return (
    <AuthCard
      background={tokens.primaryDeep}
      eyebrow={username ?? ''}
      title={t('changePassword.title')}
      description={t('changePassword.description')}
      onSubmit={submit}
    >
      {FIELDS.map(({ key, autoComplete }) => (
        <AuthField
          key={key}
          id={`change-password-${key}`}
          label={t(`me.password.${key}`)}
          type="password"
          autoComplete={autoComplete}
          value={form[key]}
          onChange={(e) => { setForm({ ...form, [key]: e.target.value }); setError(null) }}
        />
      ))}
      <AuthNote>{t('me.password.rule')}</AuthNote>
      <AuthError>{error}</AuthError>
      <AuthSubmit disabled={submitting}>{t('me.password.submit')}</AuthSubmit>
      <Button color="inherit" onClick={() => dispatch(signOut())}>{t('header.logout')}</Button>
    </AuthCard>
  )
}

export default ChangePasswordScreen
