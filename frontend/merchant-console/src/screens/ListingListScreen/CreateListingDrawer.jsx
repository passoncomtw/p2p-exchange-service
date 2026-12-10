import { useCallback, useState } from 'react'
import { Alert, Box } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { MockNotice } from 'console-web/components/MockNotice'
import { useRequest } from 'console-web/hooks/useRequest'
import { listingsApi } from 'src/apis/listings'
import { walletApi } from 'src/apis/wallet'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { Drawer } from 'src/components/Drawer'
import { Field, labelSx } from 'src/components/Field'
import { SUBMIT_RESULT, useSubmit } from 'src/hooks/useSubmit'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'
import { formatFiat, formatUnits, multiplyUnits, parseAmount, toUnits, truncateUnits } from 'src/utils/money'
import { listingTermsError } from 'src/utils/listingForm'

const TYPES = ['sell', 'buy']
const INITIAL_FORM = { type: 'sell', quantity: '', price: '32.45', min: '1000', max: '100000' }

const fetchAvailable = async () => {
  const wallets = await walletApi.wallets()
  return toUnits(wallets.find((w) => w.currency === 'USDT')?.availableBalance)
}

// 回傳 i18n key，無錯誤時回傳空字串；買幣掛單不鎖定商戶額度，不受可用餘額限制
const formError = (form, available) => {
  const quantity = parseAmount(form.quantity)
  if (form.quantity !== '' && (quantity === null || quantity <= 0n)) return 'listing.error.quantity'
  if (form.type === 'sell' && quantity > available) return 'listing.error.overAvailable'
  const termsError = listingTermsError(form)
  if (termsError) return termsError
  if (quantity !== null && toUnits(form.min) > multiplyUnits(quantity, toUnits(form.price))) return 'listing.error.minOverTotal'
  return ''
}

const typeSx = (selected) => ({
  minHeight: 44,
  p: 0,
  borderRadius: '10px',
  border: `1px solid ${selected ? tokens.textPrimary : tokens.borderStrong}`,
  bgcolor: selected ? tokens.textPrimary : tokens.bgCard,
  color: selected ? tokens.bgCard : tokens.textPrimary,
  fontFamily: 'inherit',
  fontSize: 15,
  fontWeight: selected ? 500 : 400,
  cursor: 'pointer',
})

const panelSx = { bgcolor: tokens.bgPage, display: 'flex', flexDirection: 'column' }

export const CreateListingDrawer = ({ onClose, onDone }) => {
  const { t } = useTranslation()
  const balance = useRequest(useCallback(fetchAvailable, []))
  const [form, setForm] = useState(INITIAL_FORM)
  const { busy, submit } = useSubmit()

  const buying = form.type === 'buy'
  const loaded = balance.data !== undefined && balance.data !== null
  const available = loaded ? balance.data : 0n
  const error = loaded ? formError(form, available) : ''
  const valid = loaded && form.quantity !== '' && !error
  const quantity = valid ? toUnits(form.quantity) : 0n
  const gross = `NT$ ${formatFiat(valid ? truncateUnits(multiplyUnits(quantity, toUnits(form.price)), 0) : '0')}`

  const preview = buying
    ? [
        ['willLock', t('listing.create.noLock'), 600],
        ['balance', t('listing.create.unchanged', { amount: formatUnits(available) })],
        ['willReceive', `${formatUnits(quantity)} USDT`],
        ['gross', gross],
      ]
    : [
        ['willLock', `${formatUnits(quantity)} USDT`, 600],
        ['balance', `${formatUnits(available)} → ${formatUnits(available - quantity)}`],
        ['gross', gross],
      ]

  const bind = (name) => ({
    value: form[name],
    inputMode: 'decimal',
    onChange: (event) => setForm({ ...form, [name]: event.target.value.trim() }),
  })

  // 後端拒絕時保留表單供修改，並重新讀取可用餘額
  const create = async () => {
    // 後端只接受賣出掛單：買幣僅為示意，不送出任何請求
    if (buying) {
      await submit(async () => {}, t('listing.create.mockDone'))
      onClose()
      return
    }
    const result = await submit(() => listingsApi.create({
      type: form.type,
      cryptoCurrency: 'USDT',
      fiatCurrency: 'TWD',
      totalAmount: form.quantity,
      price: form.price,
      minOrderFiat: form.min,
      maxOrderFiat: form.max,
    }), t('listing.create.done'))
    if (result === SUBMIT_RESULT.rejected) {
      balance.reload()
      return
    }
    if (result !== SUBMIT_RESULT.ignored) onDone()
  }

  return (
    <Drawer
      width={460}
      label={t('listing.create.title')}
      onClose={onClose}
      heading={<Box component="h2" sx={{ m: 0, fontSize: 20, fontWeight: 700 }}>{t('listing.create.title')}</Box>}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
        <Box component="span" sx={labelSx}>{t('listing.create.type')}</Box>
        <Box role="group" aria-label={t('listing.create.type')} sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '8px' }}>
          {TYPES.map((type) => (
            <Box component="button" type="button" key={type} aria-pressed={form.type === type} onClick={() => setForm({ ...form, type })} sx={typeSx(form.type === type)}>
              {t(`common.type.${type}`)}
            </Box>
          ))}
        </Box>
      </Box>
      {buying && <MockNotice>{t('listing.create.mockNotice')}</MockNotice>}
      <Field
        id="f-qty"
        label={t(`listing.create.quantity.${form.type}`)}
        hint={buying ? t('listing.create.unlimitedHint') : t('listing.create.availableHint', { amount: formatUnits(available) })}
        {...bind('quantity')}
      />
      <Field id="f-price" label={t('listing.field.price')} {...bind('price')} />
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '12px' }}>
        <Field id="f-min" label={t('listing.field.min')} {...bind('min')} />
        <Field id="f-max" label={t('listing.field.max')} {...bind('max')} />
      </Box>
      <Box sx={{ ...panelSx, gap: '4px', p: '12px 14px', borderRadius: '10px' }}>
        <Box component="span" sx={labelSx}>{t(`listing.create.userSees.${form.type}`)}</Box>
        <Box component="span" sx={{ fontSize: 12, lineHeight: 1.6, color: tokens.textMuted }}>{t(`listing.create.typeNote.${form.type}`)}</Box>
      </Box>
      <Box component="section" aria-label={t('listing.create.preview')} sx={{ ...panelSx, gap: '10px', p: '14px 16px', borderRadius: '12px', fontSize: 14 }}>
        {preview.map(([key, value, weight = 400]) => (
          <Box key={key} sx={{ display: 'flex', justifyContent: 'space-between', gap: '12px' }}>
            <Box component="span" sx={{ color: tokens.textMuted }}>{t(`listing.create.${key}`)}</Box>
            <Box component="span" sx={{ ...monoSx, fontWeight: weight }}>{value}</Box>
          </Box>
        ))}
      </Box>
      {balance.error && <Alert severity="error">{t('listing.create.contextFailed')}</Alert>}
      {error && <Box component="p" role="alert" sx={{ m: 0, fontSize: 13, color: tokens.danger }}>{t(error)}</Box>}
      <Box sx={{ display: 'flex', gap: '10px', mt: 'auto' }}>
        <SecondaryButton sx={{ flex: 1, minHeight: 48, px: '6px' }} onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton sx={{ flex: 2, minHeight: 48, px: '6px' }} disabled={!valid || busy} onClick={create}>{t(`listing.create.submit.${form.type}`)}</PrimaryButton>
      </Box>
    </Drawer>
  )
}
