import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { apiErrorMessage } from 'src/apis/errors'
import { Field } from 'src/components/Field'
import { FormGrid } from 'src/components/FormGrid'
import { useChangePassword } from 'src/hooks/useChangePassword'
import { findPasswordError } from 'src/utils/passwordRule'
import { tokens } from 'src/theme/tokens'

const EMPTY_FORM = { current: '', next: '', confirm: '' }

export const PasswordForm = () => {
  const { t } = useTranslation()
  const changePassword = useChangePassword()
  const [form, setForm] = useState(EMPTY_FORM)
  const [result, setResult] = useState(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event) => {
    event.preventDefault()
    const errorKey = findPasswordError(form)
    if (errorKey) {
      setResult({ ok: false, message: t(`me.password.${errorKey}`) })
      return
    }
    setSubmitting(true)
    try {
      await changePassword(form)
      setForm(EMPTY_FORM)
      setResult({ ok: true, message: t('me.password.updated') })
    } catch (error) {
      setResult({ ok: false, message: apiErrorMessage(error, t('common.loadFailed')) })
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Box component="form" noValidate onSubmit={submit} sx={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
      <FormGrid minWidth={220} rowGap={16} columnGap={16}>
        {Object.keys(EMPTY_FORM).map((field) => (
          <Field
            key={field}
            type="password"
            label={t(`me.password.${field}`)}
            placeholder={field === 'next' ? t('me.password.rule') : undefined}
            autoComplete={field === 'current' ? 'current-password' : 'new-password'}
            value={form[field]}
            onChange={(e) => { setForm({ ...form, [field]: e.target.value }); setResult(null) }}
          />
        ))}
      </FormGrid>
      {result && <Typography role="status" sx={{ fontSize: 13, color: result.ok ? tokens.success : tokens.danger }}>{result.message}</Typography>}
      <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Button variant="contained" type="submit" disabled={submitting}>{t('me.password.submit')}</Button>
      </Box>
    </Box>
  )
}
