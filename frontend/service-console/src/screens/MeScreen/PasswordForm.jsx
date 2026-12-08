import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Box, Button, TextField } from '@mui/material'
import { meApi } from 'src/apis/mock/me'
import { FormGrid } from 'src/components/FormGrid'
import { isStrongPassword } from 'src/utils/validators'

const EMPTY_FORM = { current: '', next: '', confirm: '' }

const findFormError = ({ current, next, confirm }) => {
  if (!current) return 'currentRequired'
  if (!isStrongPassword(next)) return 'weak'
  if (next !== confirm) return 'mismatch'
  return null
}

export const PasswordForm = () => {
  const { t } = useTranslation()
  const [form, setForm] = useState(EMPTY_FORM)
  const [result, setResult] = useState(null)

  const submit = async (event) => {
    event.preventDefault()
    const error = findFormError(form)
    if (error) {
      setResult({ severity: 'error', key: error })
      return
    }
    await meApi.changePassword(form)
    setForm(EMPTY_FORM)
    setResult({ severity: 'success', key: 'updated' })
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
      {result && <Alert severity={result.severity}>{t(`me.password.${result.key}`)}</Alert>}
      <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Button variant="contained" type="submit">{t('me.password.submit')}</Button>
      </Box>
    </Box>
  )
}
