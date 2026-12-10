import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Box, Button, Dialog, DialogActions, DialogContent, DialogTitle,
  FormControl, FormControlLabel, FormLabel, Radio, RadioGroup, Typography,
} from '@mui/material'
import { Field } from 'src/components/Field'
import { adminsApi } from 'src/apis/admins'
import { apiErrorMessage } from 'src/apis/errors'
import { isAdminUsername, isEmail } from 'src/utils/validators'
import { tokens } from 'src/theme/tokens'
import { ROLES } from './roles'

const EMPTY_FORM = { username: '', name: '', role: 'cs' }
const NAME_MAX_LENGTH = 100

const findFormError = ({ username, name }) => {
  // 依設計稿帳號須為 Email，同時要符合後端的帳號規則
  if (!isEmail(username) || !isAdminUsername(username)) return 'usernameInvalid'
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
        <Field label={t('admin.form.account')} type="email" placeholder="name@company.com" value={form.username} onChange={change('username')} autoComplete="off" />
        <Field label={t('admin.column.name')} value={form.name} onChange={change('name')} />
        <FormControl>
          <FormLabel sx={{ fontSize: 14, fontWeight: 500, color: tokens.textPrimary, mb: '6px', '&.Mui-focused': { color: tokens.textPrimary } }}>
            {t('admin.column.role')}
          </FormLabel>
          <RadioGroup value={form.role} onChange={change('role')} sx={{ gap: '4px' }}>
            {ROLES.map((role) => (
              <FormControlLabel
                key={role}
                value={role}
                sx={{ m: 0, minHeight: 44, py: '6px', alignItems: 'flex-start', gap: '10px' }}
                control={<Radio size="small" sx={{ p: 0, mt: '2px' }} />}
                label={
                  <Box sx={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
                    <Typography sx={{ fontSize: 14 }}>{t(`admin.role.${role}`)}</Typography>
                    <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{t(`admin.roleDescription.${role}`)}</Typography>
                  </Box>
                }
              />
            ))}
          </RadioGroup>
        </FormControl>
        <Typography sx={{ fontSize: 12, lineHeight: 1.6, color: tokens.textMuted }}>{t('admin.createHint')}</Typography>
        {error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{error}</Typography>}
      </DialogContent>
      <DialogActions>
        <Button variant="outlined" color="inherit" onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="contained" type="submit" sx={{ '&&': { px: '18px' } }} disabled={submitting}>{t('admin.submit')}</Button>
      </DialogActions>
    </Dialog>
  )
}
