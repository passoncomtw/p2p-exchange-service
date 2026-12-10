import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Alert, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, MenuItem, TextField,
} from '@mui/material'
import { membersApi } from 'src/apis/members'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { isManualDepositAmount, MANUAL_DEPOSIT_DECIMALS } from 'src/utils/validators'

const CURRENCIES = ['USDT', 'TWD']

// 手動入金直接增加可用餘額並寫入帳務流水（deposit），不可撤銷；成功後由 onDone 帶回入金後的餘額
export const ManualDepositDialog = ({ member, onClose, onDone }) => {
  const { t } = useTranslation()
  const [currency, setCurrency] = useState(CURRENCIES[0])
  const [amount, setAmount] = useState('')
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event) => {
    event.preventDefault()
    if (submitting) return
    const value = amount.trim()
    if (!isManualDepositAmount(value)) {
      setError(t('member.deposit.amountInvalid', { decimals: MANUAL_DEPOSIT_DECIMALS }))
      return
    }
    setSubmitting(true)
    try {
      const result = await membersApi.deposit(member.id, { currency, amount: value })
      onDone({ currency, amount: value, availableBalance: result.available_balance })
    } catch (requestError) {
      setSubmitting(false)
      if (isHandledGlobally(requestError)) return
      setError(apiErrorMessage(requestError, t('common.loadFailed')))
    }
  }

  return (
    <Dialog open onClose={submitting ? undefined : onClose} fullWidth maxWidth="xs" slotProps={{ paper: { component: 'form', noValidate: true, onSubmit: submit } }}>
      <DialogTitle>{t('member.deposit.title')}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <DialogContentText>{t('member.deposit.body', { username: member.username, uid: member.id })}</DialogContentText>
        <TextField
          select
          label={t('common.currency')}
          value={currency}
          onChange={(e) => setCurrency(e.target.value)}
          sx={{ mt: '6px' }}
        >
          {CURRENCIES.map((code) => <MenuItem key={code} value={code}>{code}</MenuItem>)}
        </TextField>
        <TextField
          label={t('member.deposit.amount')}
          value={amount}
          onChange={(e) => { setAmount(e.target.value); setError(null) }}
          slotProps={{ htmlInput: { inputMode: 'decimal' } }}
          autoFocus
        />
        {error && <Alert severity="error">{error}</Alert>}
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={submitting} onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="contained" color="error" type="submit" disabled={submitting}>{t('member.deposit.confirm')}</Button>
      </DialogActions>
    </Dialog>
  )
}
