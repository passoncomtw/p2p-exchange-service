import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Typography } from '@mui/material'
import { apiErrorMessage } from 'src/apis/errors'
import { AuthCard, AuthError, AuthField, AuthSubmit } from 'console-web/components/AuthCard'
import { useChangePassword } from 'src/hooks/useChangePassword'
import { tokens } from 'src/theme/tokens'
import { findPasswordError } from 'src/utils/passwordRule'
import { heldPassword } from 'src/utils/pendingPassword'

const EMPTY_FORM = { current: '', next: '', confirm: '' }

const FIELDS = {
  current: { autoComplete: 'current-password' },
  next: { autoComplete: 'new-password', placeholder: 'me.password.rule' },
  confirm: { autoComplete: 'new-password' },
}

// 首次登入或被重設密碼後強制顯示；完成後 ProtectedRoute 會導回首頁
const ChangePasswordScreen = () => {
  const { t } = useTranslation()
  const changePassword = useChangePassword()
  // 剛登入時沿用登入密碼；重新整理後沒有暫存值，才請使用者輸入目前密碼
  const [loginPassword] = useState(heldPassword)
  const fields = Object.keys(FIELDS).filter((key) => key !== 'current' || !loginPassword)
  const [form, setForm] = useState(EMPTY_FORM)
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event) => {
    event.preventDefault()
    const values = { ...form, current: loginPassword ?? form.current }
    const errorKey = findPasswordError(values)
    if (errorKey) {
      setError(t(errorKey === 'mismatch' ? 'changePassword.mismatch' : `me.password.${errorKey}`))
      return
    }
    setSubmitting(true)
    try {
      await changePassword(values)
    } catch (requestError) {
      setError(apiErrorMessage(requestError, t('common.loadFailed')))
      setSubmitting(false)
    }
  }

  return (
    <AuthCard
      background={tokens.primaryDeep}
      eyebrow={t('login.eyebrow')}
      title={t('login.title')}
      description={t('login.description')}
      onSubmit={submit}
    >
      <Typography
        role="status"
        sx={{ p: '10px 12px', bgcolor: tokens.warningBg, borderRadius: '10px', fontSize: 13, lineHeight: 1.6, color: tokens.warning }}
      >
        {t('changePassword.notice')}
      </Typography>
      {fields.map((key) => (
        <AuthField
          key={key}
          id={`change-password-${key}`}
          label={t(`me.password.${key}`)}
          type="password"
          autoComplete={FIELDS[key].autoComplete}
          placeholder={FIELDS[key].placeholder && t(FIELDS[key].placeholder)}
          value={form[key]}
          onChange={(e) => { setForm({ ...form, [key]: e.target.value }); setError(null) }}
        />
      ))}
      <AuthError>{error}</AuthError>
      <AuthSubmit disabled={submitting}>{t('changePassword.submit')}</AuthSubmit>
    </AuthCard>
  )
}

export default ChangePasswordScreen
