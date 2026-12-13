import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Typography } from '@mui/material'
import { paymentMethodsApi } from 'src/apis/paymentMethods'
import { SUBMIT_RESULT, useSubmit } from 'src/hooks/useSubmit'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { ConfirmDialog } from 'src/components/ConfirmDialog'
import { Field } from 'src/components/Field'
import { Modal, ModalActions } from 'src/components/Modal'
import { SummaryList } from 'src/components/SummaryList'
import { tokens } from 'src/theme/tokens'
import { isTotpCode } from 'src/utils/totp'
import { FIELDS, MAX_LENGTH, findFormError } from './PaymentMethodDialog'

// 與後端一致：帳號只允許數字與連字號
const ACCOUNT_NUMBER_PATTERN = /^[0-9-]+$/

const findChangeError = (values) =>
  findFormError(values) || (ACCOUNT_NUMBER_PATTERN.test(values.accountNumber) ? '' : 'accountNumberFormat')

const accountItems = (account, t) => FIELDS.map((field) => ({
  label: t(`profile.paymentMethod.${field}`), value: account[field], mono: field === 'accountNumber',
}))

// 更換收款帳戶：填寫新帳戶後於確認視窗輸入二次驗證碼送出。
// 驗證碼錯誤或後端拒絕時留在確認視窗重新輸入；成功或無法確認結果時關閉並重新整理列表，避免重複送出
export const ChangePaymentMethodDialog = ({ current, onClose, onDone }) => {
  const { t } = useTranslation()
  const [form, setForm] = useState({ bankName: '', accountName: '', accountNumber: '' })
  const [error, setError] = useState('')
  const [values, setValues] = useState(null)
  const [totpCode, setTotpCode] = useState('')
  const { busy, submit } = useSubmit()

  const next = () => {
    const trimmed = Object.fromEntries(FIELDS.map((field) => [field, form[field].trim()]))
    const formError = findChangeError(trimmed)
    setError(formError)
    if (!formError) setValues(trimmed)
  }

  const successMessage = (result) => (result?.activeOrderCount > 0
    ? t('profile.paymentMethod.changedWithActiveOrders', { count: result.activeOrderCount })
    : t('profile.paymentMethod.changed'))

  const change = async () => {
    const result = await submit(() => paymentMethodsApi.change(current.id, { ...values, totpCode }), successMessage)
    if (result === SUBMIT_RESULT.rejected) {
      setTotpCode('')
      return
    }
    if (result !== SUBMIT_RESULT.ignored) onDone()
  }

  const closeConfirm = () => {
    setValues(null)
    setTotpCode('')
  }

  return (
    <Modal title={t('profile.paymentMethod.changeTitle')} onClose={busy ? undefined : onClose}>
      <Typography sx={{ fontSize: 13, color: tokens.textSecondary }}>{t('profile.paymentMethod.currentAccount')}</Typography>
      <SummaryList items={accountItems(current, t)} />
      {FIELDS.map((field) => (
        <Field
          key={field}
          id={`pm-change-${field}`}
          label={t(`profile.paymentMethod.new.${field}`)}
          value={form[field]}
          onChange={(e) => { setForm({ ...form, [field]: e.target.value }); setError('') }}
        />
      ))}
      {error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{t(`profile.paymentMethod.error.${error}`, { max: MAX_LENGTH[error.replace(/TooLong$/, '')] })}</Typography>}
      <Typography sx={{ fontSize: 12, lineHeight: 1.6, color: tokens.textMuted }}>{t('profile.paymentMethod.changeNote')}</Typography>
      <ModalActions>
        <SecondaryButton onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton disabled={busy} onClick={next}>{t('profile.paymentMethod.changeSubmit')}</PrimaryButton>
      </ModalActions>
      {values && (
        <ConfirmDialog
          title={t('profile.paymentMethod.confirmTitle')}
          items={accountItems(values, t)}
          warning={t('profile.paymentMethod.changeWarning')}
          confirmLabel={t('profile.paymentMethod.confirm')}
          busy={busy}
          confirmDisabled={!isTotpCode(totpCode)}
          onConfirm={change}
          onClose={closeConfirm}
        >
          <Field
            id="pm-change-totp"
            label={t('profile.paymentMethod.totpLabel')}
            placeholder={t('profile.paymentMethod.totpPlaceholder')}
            inputMode="numeric"
            maxLength={6}
            autoComplete="one-time-code"
            value={totpCode}
            onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
          />
        </ConfirmDialog>
      )}
    </Modal>
  )
}
