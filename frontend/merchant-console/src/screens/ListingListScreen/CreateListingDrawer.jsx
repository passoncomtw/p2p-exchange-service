import { useCallback, useState } from 'react'
import { Alert, Box, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { DetailDrawer } from 'src/components/DetailDrawer'
import { useRequest } from 'src/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { listingsApi } from 'src/apis/listings'
import { paymentMethodsApi } from 'src/apis/paymentMethods'
import { walletApi } from 'src/apis/wallet'
import { useSubmit } from 'src/hooks/useSubmit'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { ConfirmDialog } from 'src/components/ConfirmDialog'
import { Field } from 'src/components/Field'
import { SummaryList } from 'src/components/SummaryList'
import { EMPTY, formatFiat, formatUnits, multiplyUnits, parseAmount, toUnits, truncateUnits } from 'src/utils/money'
import { listingTermsError } from 'src/utils/listingForm'

// 單位：分鐘
const PAYMENT_TIME_LIMIT_MINUTES = 15

const fetchContext = async () => {
  const [wallets, paymentMethods] = await Promise.all([walletApi.wallets(), paymentMethodsApi.list()])
  return {
    available: toUnits(wallets.find((w) => w.currency === 'USDT')?.availableBalance),
    account: paymentMethods.find((method) => method.isActive),
  }
}

// 回傳 i18n key，無錯誤時回傳空字串
const quantityError = (form, available) => {
  const quantity = parseAmount(form.quantity)
  if (quantity === null || quantity <= 0n) return 'listing.error.quantity'
  if (quantity > available) return 'listing.error.overAvailable'
  const termsError = listingTermsError(form)
  if (termsError) return termsError
  if (toUnits(form.min) > multiplyUnits(quantity, toUnits(form.price))) return 'listing.error.minOverTotal'
  return ''
}

const Note = ({ title, children }) => (
  <Box sx={{ p: '12px 14px', bgcolor: tokens.bgPage, borderRadius: '10px' }}>
    <Typography sx={{ fontSize: 14, fontWeight: 500 }}>{title}</Typography>
    <Typography sx={{ fontSize: 12, lineHeight: 1.6, color: tokens.textMuted }}>{children}</Typography>
  </Box>
)

export const CreateListingDrawer = ({ onClose, onDone }) => {
  const { t } = useTranslation()
  const context = useRequest(useCallback(fetchContext, []))
  const [form, setForm] = useState({ quantity: '', price: '32.45', min: '1000', max: '100000' })
  const [confirming, setConfirming] = useState(false)
  const { busy, submit } = useSubmit()

  const available = context.data?.available ?? 0n
  const account = context.data?.account
  const error = context.data ? quantityError(form, available) : ''
  const valid = Boolean(context.data && account && !error)
  const quantity = valid ? toUnits(form.quantity) : 0n
  const gross = valid ? truncateUnits(multiplyUnits(quantity, toUnits(form.price)), 2) : '0'

  const bind = (name) => ({
    value: form[name],
    inputProps: { inputMode: 'decimal' },
    onChange: (event) => setForm({ ...form, [name]: event.target.value.trim() }),
  })

  const create = async () => {
    await submit(() => listingsApi.create({
      type: 'sell',
      cryptoCurrency: 'USDT',
      fiatCurrency: 'TWD',
      totalAmount: form.quantity,
      price: form.price,
      minOrderFiat: form.min,
      maxOrderFiat: form.max,
      paymentTimeLimit: PAYMENT_TIME_LIMIT_MINUTES,
      paymentMethodId: account.id,
    }), t('listing.create.done'))
    onDone()
  }

  return (
    <DetailDrawer open width={460} title={t('listing.create.title')} onClose={onClose}>
      <Field id="f-qty" label={t('listing.create.quantity')} hint={t('listing.create.availableHint', { amount: context.data ? formatUnits(available) : EMPTY })} {...bind('quantity')} />
      <Field id="f-price" label={t('listing.field.price')} {...bind('price')} />
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '12px' }}>
        <Field id="f-min" label={t('listing.field.min')} {...bind('min')} />
        <Field id="f-max" label={t('listing.field.max')} {...bind('max')} />
      </Box>
      <Note title={account ? t('listing.create.accountWith', { bank: account.bankName, number: account.accountNumber }) : t('listing.create.account')}>
        {t('listing.create.accountNote')}
      </Note>
      <Box>
        <Typography sx={{ fontSize: 14, fontWeight: 500 }}>{t('listing.create.timeLimit')}</Typography>
        <Typography sx={{ fontSize: 15 }}>{t('listing.create.timeLimitValue', { minutes: PAYMENT_TIME_LIMIT_MINUTES })}</Typography>
      </Box>
      <Box component="section" aria-label={t('listing.create.preview')}>
        <SummaryList
          items={[
            [t('listing.create.willLock'), `${formatUnits(quantity)} USDT`],
            [t('listing.create.balance'), `${formatUnits(available)} → ${formatUnits(available - quantity)}`],
            [t('listing.create.gross'), `NT$ ${formatFiat(gross)}`],
          ]}
        />
      </Box>
      {context.error && <Alert severity="error">{t('listing.create.contextFailed')}</Alert>}
      {context.data && !account && <Alert severity="warning">{t('listing.create.noAccount')}</Alert>}
      {form.quantity !== '' && error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{t(error)}</Typography>}
      <Box sx={{ display: 'flex', gap: '10px' }}>
        <SecondaryButton sx={{ flex: 1, minHeight: 48 }} onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton sx={{ flex: 2, minHeight: 48 }} disabled={!valid || busy} onClick={() => setConfirming(true)}>{t('listing.create.submit')}</PrimaryButton>
      </Box>
      {confirming && (
        <ConfirmDialog
          title={t('listing.create.confirmTitle')}
          items={[
            [t('listing.create.lockAmount'), `${form.quantity} USDT`],
            [t('listing.create.price'), `NT$ ${form.price}`],
            [t('listing.create.limit'), `NT$ ${form.min} – ${form.max}`],
          ]}
          warning={t('listing.create.warning')}
          confirmLabel={t('listing.create.confirm')}
          busy={busy}
          onConfirm={create}
          onClose={() => setConfirming(false)}
        />
      )}
    </DetailDrawer>
  )
}
