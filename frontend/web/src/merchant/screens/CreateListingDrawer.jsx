import { useCallback, useState } from 'react'
import { Alert, Box, Typography } from '@mui/material'
import { DetailDrawer } from 'src/components/DetailDrawer'
import { useRequest } from 'src/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { merchantApi } from 'src/merchant/apis/merchant'
import { useSubmit } from 'src/merchant/hooks/useSubmit'
import { ConfirmDialog, Field, PrimaryButton, SecondaryButton, SummaryList } from 'src/merchant/components/ui'
import { EMPTY, formatFiat, formatUnits, multiplyUnits, parseAmount, toUnits, truncateUnits } from 'src/merchant/utils/money'
import { listingTermsError } from 'src/merchant/utils/listingForm'

// 單位：分鐘
const PAYMENT_TIME_LIMIT_MINUTES = 15

const fetchContext = async () => {
  const [wallets, paymentMethods] = await Promise.all([merchantApi.wallets(), merchantApi.paymentMethods()])
  return {
    available: toUnits(wallets.find((w) => w.currency === 'USDT')?.availableBalance),
    account: paymentMethods.find((method) => method.isActive),
  }
}

const quantityError = (form, available) => {
  const quantity = parseAmount(form.quantity)
  if (quantity === null || quantity <= 0n) return '請輸入有效的出售總量'
  if (quantity > available) return '出售總量超過可用餘額'
  const termsError = listingTermsError(form)
  if (termsError) return termsError
  if (toUnits(form.min) > multiplyUnits(quantity, toUnits(form.price))) return '單筆最低超過掛單總額'
  return ''
}

const Note = ({ title, children }) => (
  <Box sx={{ p: '12px 14px', bgcolor: tokens.bgPage, borderRadius: '10px' }}>
    <Typography sx={{ fontSize: 14, fontWeight: 500 }}>{title}</Typography>
    <Typography sx={{ fontSize: 12, lineHeight: 1.6, color: tokens.textMuted }}>{children}</Typography>
  </Box>
)

export const CreateListingDrawer = ({ onClose, onDone }) => {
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
    await submit(() => merchantApi.createListing({
      type: 'sell',
      cryptoCurrency: 'USDT',
      fiatCurrency: 'TWD',
      totalAmount: form.quantity,
      price: form.price,
      minOrderFiat: form.min,
      maxOrderFiat: form.max,
      paymentTimeLimit: PAYMENT_TIME_LIMIT_MINUTES,
      paymentMethodId: account.id,
    }), '掛單已建立')
    onDone()
  }

  return (
    <DetailDrawer open width={460} title="建立掛單" onClose={onClose}>
      <Field id="f-qty" label="出售總量（USDT）" hint={`可用 ${context.data ? formatUnits(available) : EMPTY} USDT`} {...bind('quantity')} />
      <Field id="f-price" label="單價（TWD / USDT）" {...bind('price')} />
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '12px' }}>
        <Field id="f-min" label="單筆最低（TWD）" {...bind('min')} />
        <Field id="f-max" label="單筆最高（TWD）" {...bind('max')} />
      </Box>
      <Note title={account ? `收款帳戶：${account.bankName} ${account.accountNumber}` : '收款帳戶'}>
        目前尚未串接綠界收款，建立掛單使用此商家帳號的收款帳戶。
      </Note>
      <Box>
        <Typography sx={{ fontSize: 14, fontWeight: 500 }}>買家付款時限</Typography>
        <Typography sx={{ fontSize: 15 }}>{PAYMENT_TIME_LIMIT_MINUTES} 分鐘（由平台系統設定決定，掛單不可設定）</Typography>
      </Box>
      <Box component="section" aria-label="鎖定預覽">
        <SummaryList
          items={[
            ['將鎖定', `${formatUnits(quantity)} USDT`],
            ['可用餘額', `${formatUnits(available)} → ${formatUnits(available - quantity)}`],
            ['全數售出可收', `NT$ ${formatFiat(gross)}`],
          ]}
        />
      </Box>
      {context.error && <Alert severity="error">無法讀取可用餘額與收款帳戶，請稍後再試。</Alert>}
      {context.data && !account && <Alert severity="warning">尚未設定收款帳戶，無法建立掛單，請洽營運。</Alert>}
      {form.quantity !== '' && error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{error}</Typography>}
      <Box sx={{ display: 'flex', gap: '10px' }}>
        <SecondaryButton sx={{ flex: 1, minHeight: 48 }} onClick={onClose}>取消</SecondaryButton>
        <PrimaryButton sx={{ flex: 2, minHeight: 48 }} disabled={!valid || busy} onClick={() => setConfirming(true)}>建立並鎖定額度</PrimaryButton>
      </Box>
      {confirming && (
        <ConfirmDialog
          title="確認建立掛單"
          items={[
            ['鎖定數量', `${form.quantity} USDT`],
            ['單價', `NT$ ${form.price}`],
            ['單筆限額', `NT$ ${form.min} – ${form.max}`],
          ]}
          warning="建立後立即上架，並自可用餘額鎖定上述數量。"
          confirmLabel="確認建立"
          busy={busy}
          onConfirm={create}
          onClose={() => setConfirming(false)}
        />
      )}
    </DetailDrawer>
  )
}
