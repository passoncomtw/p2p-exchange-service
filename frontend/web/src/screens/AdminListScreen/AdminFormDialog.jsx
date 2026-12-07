import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle,
  FormControl, FormControlLabel, FormLabel, Radio, RadioGroup, TextField, Typography,
} from '@mui/material'
import { adminsApi } from 'src/apis/mock/admins'
import { isEmail } from 'src/utils/validators'
import { tokens } from 'src/theme/tokens'
import { ROLES } from './roles'

const EMPTY_FORM = { account: '', name: '', role: 'cs' }

export const AdminFormDialog = ({ onClose, onCreated }) => {
  const { t } = useTranslation()
  const [form, setForm] = useState(EMPTY_FORM)
  const [errorKey, setErrorKey] = useState(null)

  const change = (field) => (event) => {
    setForm({ ...form, [field]: event.target.value })
    setErrorKey(null)
  }

  const findFormError = async ({ account, name }) => {
    if (!isEmail(account)) return 'emailInvalid'
    if (await adminsApi.exists(account)) return 'accountTaken'
    if (!name) return 'nameRequired'
    return null
  }

  const submit = async (event) => {
    event.preventDefault()
    const values = { ...form, account: form.account.trim(), name: form.name.trim() }
    const error = await findFormError(values)
    if (error) {
      setErrorKey(error)
      return
    }
    await adminsApi.create(values)
    onCreated()
  }

  return (
    <Dialog open onClose={onClose} fullWidth maxWidth="xs" slotProps={{ paper: { component: 'form', noValidate: true, onSubmit: submit } }}>
      <DialogTitle>{t('admin.create')}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <TextField sx={{ mt: '6px' }} label={t('admin.form.account')} value={form.account} onChange={change('account')} autoComplete="off" />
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
        {errorKey && <Alert severity="error">{t(`admin.error.${errorKey}`)}</Alert>}
      </DialogContent>
      <DialogActions>
        <Button color="inherit" onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="contained" type="submit">{t('admin.submit')}</Button>
      </DialogActions>
    </Dialog>
  )
}
