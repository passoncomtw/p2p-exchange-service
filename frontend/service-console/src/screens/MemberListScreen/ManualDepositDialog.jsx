import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle } from '@mui/material'
import { FilterTabs } from 'src/components/FilterTabs'
import { Field } from 'src/components/Field'
import { membersApi } from 'src/apis/members'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { isPositiveAmount } from 'src/utils/validators'

const CURRENCIES = ['USDT', 'TWD']

// 手動入金直接增加使用者可用餘額且無法撤銷；成功後由 onDone 通知列表
export const ManualDepositDialog = ({ member, onClose, onDone }) => {
  const { t } = useTranslation()
  const [currency, setCurrency] = useState(CURRENCIES[0])
  const [amount, setAmount] = useState('')
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)
  const valid = isPositiveAmount(amount.trim())

  const submit = async (event) => {
    event.preventDefault()
    if (!valid || submitting) return
    setSubmitting(true)
    try {
      const result = await membersApi.deposit(member.id, { currency, amount: amount.trim() })
      onDone({ currency, amount: amount.trim(), balance: result?.available_balance })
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
        <DialogContentText>{t('member.deposit.body', { id: member.id })}</DialogContentText>
        <FilterTabs label={t('member.deposit.currency')} value={currency} onChange={setCurrency} options={CURRENCIES.map((code) => ({ value: code, label: code }))} />
        <Field
          label={t('member.deposit.amount')}
          value={amount}
          onChange={(e) => { setAmount(e.target.value); setError(null) }}
          error={amount !== '' && !valid}
          helperText={amount !== '' && !valid ? t('member.deposit.amountInvalid') : ' '}
          inputProps={{ inputMode: 'decimal' }}
          autoFocus
        />
        {error && <Alert severity="error">{error}</Alert>}
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={submitting} onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="contained" type="submit" disabled={!valid || submitting}>{t('member.deposit.confirm')}</Button>
      </DialogActions>
    </Dialog>
  )
}
