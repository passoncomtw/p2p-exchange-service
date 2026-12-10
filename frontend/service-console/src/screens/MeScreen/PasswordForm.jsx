import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Box, Button, TextField } from '@mui/material'
import { apiErrorMessage } from 'src/apis/errors'
import { FormGrid } from 'src/components/FormGrid'
import { useChangePassword } from 'src/hooks/useChangePassword'
import { findPasswordFormError } from 'console-web/utils/password'

const EMPTY_FORM = { current: '', next: '', confirm: '' }

export const PasswordForm = () => {
  const { t } = useTranslation()
  const changePassword = useChangePassword()
  const [form, setForm] = useState(EMPTY_FORM)
  const [result, setResult] = useState(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event) => {
    event.preventDefault()
    const errorKey = findPasswordFormError(form)
    if (errorKey) {
      setResult({ severity: 'error', message: t(`me.password.${errorKey}`) })
      return
    }
    setSubmitting(true)
    try {
      await changePassword(form)
      setForm(EMPTY_FORM)
      setResult({ severity: 'success', message: t('me.password.updated') })
    } catch (error) {
      setResult({ severity: 'error', message: apiErrorMessage(error, t('common.loadFailed')) })
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Box component="form" noValidate onSubmit={submit} sx={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
      <FormGrid minWidth={220}>
        {Object.keys(EMPTY_FORM).map((field) => (
          <TextField
            key={field}
            type="password"
            label={t(`me.password.${field}`)}
            helperText={field === 'next' ? t('me.password.rule') : undefined}
            autoComplete={field === 'current' ? 'current-password' : 'new-password'}
            value={form[field]}
            onChange={(e) => { setForm({ ...form, [field]: e.target.value }); setResult(null) }}
          />
        ))}
      </FormGrid>
      {result && <Alert severity={result.severity}>{result.message}</Alert>}
      <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Button variant="contained" type="submit" disabled={submitting}>{t('me.password.submit')}</Button>
      </Box>
    </Box>
  )
}
