import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Typography } from '@mui/material'
import { paymentMethodsApi } from 'src/apis/paymentMethods'
import { SUBMIT_RESULT, useSubmit } from 'src/hooks/useSubmit'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { Field } from 'src/components/Field'
import { Modal, ModalActions } from 'src/components/Modal'
import { tokens } from 'src/theme/tokens'

export const FIELDS = ['bankName', 'accountName', 'accountNumber']
// 欄位長度上限與資料表 payment_methods 一致
export const MAX_LENGTH = { bankName: 100, accountName: 100, accountNumber: 50 }

// 回傳 i18n key 的最後一段，無錯誤時回傳空字串
export const findFormError = (values) => {
  const missing = FIELDS.find((field) => !values[field])
  if (missing) return `${missing}Required`
  const tooLong = FIELDS.find((field) => [...values[field]].length > MAX_LENGTH[field])
  if (tooLong) return `${tooLong}TooLong`
  return ''
}

// 欄位與 App 的新增收款帳戶相同（type 固定為銀行轉帳）
export const PaymentMethodDialog = ({ onClose, onDone }) => {
  const { t } = useTranslation()
  const [form, setForm] = useState({ bankName: '', accountName: '', accountNumber: '' })
  const [error, setError] = useState('')
  const { busy, submit } = useSubmit()

  const save = async () => {
    const values = Object.fromEntries(FIELDS.map((field) => [field, form[field].trim()]))
    const formError = findFormError(values)
    setError(formError)
    if (formError) return
    const result = await submit(() => paymentMethodsApi.create(values), t('profile.paymentMethod.created'))
    if (result === SUBMIT_RESULT.done || result === SUBMIT_RESULT.unknown) onDone()
  }

  return (
    <Modal title={t('profile.paymentMethod.add')} onClose={busy ? undefined : onClose}>
      {FIELDS.map((field) => (
        <Field
          key={field}
          id={`pm-${field}`}
          label={t(`profile.paymentMethod.${field}`)}
          value={form[field]}
          onChange={(e) => { setForm({ ...form, [field]: e.target.value }); setError('') }}
        />
      ))}
      {error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{t(`profile.paymentMethod.error.${error}`, { max: MAX_LENGTH[error.replace(/TooLong$/, '')] })}</Typography>}
      <ModalActions>
        <SecondaryButton disabled={busy} onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton disabled={busy} onClick={save}>{t('common.save')}</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}
