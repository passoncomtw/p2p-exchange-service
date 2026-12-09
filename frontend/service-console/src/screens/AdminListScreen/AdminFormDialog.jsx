import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle,
  FormControl, FormControlLabel, FormLabel, Radio, RadioGroup, TextField, Typography,
} from '@mui/material'
import { adminsApi } from 'src/apis/admins'
import { apiErrorMessage } from 'src/apis/errors'
import { isAdminUsername } from 'src/utils/validators'
import { tokens } from 'src/theme/tokens'
import { ROLES } from './roles'

const EMPTY_FORM = { username: '', name: '', role: 'cs' }
const NAME_MAX_LENGTH = 100

const findFormError = ({ username, name }) => {
  if (!isAdminUsername(username)) return 'usernameInvalid'
  if (!name) return 'nameRequired'
  if ([...name].length > NAME_MAX_LENGTH) return 'nameTooLong'
  return null
}

// 建立成功後把後端回傳的臨時密碼交給 onCreated 顯示一次
export const AdminFormDialog = ({ onClose, onCreated }) => {
  const { t } = useTranslation()
  const [form, setForm] = useState(EMPTY_FORM)
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)

  const change = (field) => (event) => {
    setForm({ ...form, [field]: event.target.value })
    setError(null)
  }

  const submit = async (event) => {
    event.preventDefault()
    const values = { ...form, username: form.username.trim(), name: form.name.trim() }
    const errorKey = findFormError(values)
    if (errorKey) {
      setError(t(`admin.error.${errorKey}`))
      return
    }
    setSubmitting(true)
    try {
      onCreated(await adminsApi.create(values))
    } catch (requestError) {
      setError(apiErrorMessage(requestError, t('common.loadFailed')))
      setSubmitting(false)
    }
  }

  return (
    <Dialog open onClose={onClose} fullWidth maxWidth="xs" slotProps={{ paper: { component: 'form', noValidate: true, onSubmit: submit } }}>
      <DialogTitle>{t('admin.create')}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <TextField sx={{ mt: '6px' }} label={t('admin.column.account')} helperText={t('admin.form.usernameRule')} value={form.username} onChange={change('username')} autoComplete="off" />
        <TextField label={t('admin.column.name')} value={form.name} onChange={change('name')} />
        <FormControl>
          <FormLabel>{t('admin.column.role')}</FormLabel>
          <RadioGroup value={form.role} onChange={change('role')}>
            {ROLES.map((role) => (
              <FormControlLabel
                key={role}
                value={role}
                control={<Radio />}
                label={
                  <>
                    <Typography sx={{ fontSize: 14 }}>{t(`admin.role.${role}`)}</Typography>
                    <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{t(`admin.roleDescription.${role}`)}</Typography>
                  </>
                }
              />
            ))}
          </RadioGroup>
        </FormControl>
        <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{t('admin.createHint')}</Typography>
        {error && <Alert severity="error">{error}</Alert>}
      </DialogContent>
      <DialogActions>
        <Button color="inherit" onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="contained" type="submit" disabled={submitting}>{t('admin.submit')}</Button>
      </DialogActions>
    </Dialog>
  )
}
