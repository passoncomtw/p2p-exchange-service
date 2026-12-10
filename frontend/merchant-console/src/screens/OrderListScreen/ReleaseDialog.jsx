import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Checkbox, FormControlLabel, Typography } from '@mui/material'
import { ordersApi } from 'src/apis/orders'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { Modal, ModalActions } from 'src/components/Modal'
import { SummaryList } from 'src/components/SummaryList'
import { useRequest } from 'console-web/hooks/useRequest'
import { useSubmit } from 'src/hooks/useSubmit'
import { tokens } from 'src/theme/tokens'
import { EMPTY, formatUsdt } from 'src/utils/money'
import { canRelease, formatTwdAmount, isShortRelease, paymentMethodLabel } from './orderFields'

const withUnit = (text) => (formatUsdt(text) === EMPTY ? EMPTY : `${formatUsdt(text)} USDT`)

// 放行不可撤回：顯示與勾選的金額一律取自開啟視窗時重新查詢的訂單詳情
export const ReleaseDialog = ({ order: row, onClose, onDone }) => {
  const { t } = useTranslation()
  const [checked, setChecked] = useState(false)
  const { busy, submit } = useSubmit()
  const { data, error } = useRequest(useCallback(() => ordersApi.get(row.id), [row.id]))
  const order = data ?? {}
  const ready = Boolean(data) && canRelease(data) && data.releasableAmount != null

  const release = async () => {
    await submit(() => ordersApi.confirm(row.id), t('order.released'))
    onDone()
  }

  return (
    <Modal title={t('order.releaseAction')} maxWidth={480} onClose={busy ? undefined : onClose}>
      {error && <Alert severity="error">{t('common.loadFailed')}</Alert>}
      <SummaryList
        items={[
          [t('order.release.fiat'), formatTwdAmount(order.fiatAmount)],
          [t('order.release.paid'), formatTwdAmount(order.paidAmount)],
          [t('order.field.payment'), paymentMethodLabel(order, t)],
          [t('order.field.tradeNo'), order.gatewayTradeNo ?? EMPTY],
          [t('order.release.quantity'), withUnit(order.cryptoAmount)],
          [t('order.release.amount'), withUnit(order.releasableAmount)],
          [t('order.column.orderNo'), row.orderNo],
        ]}
      />
      {ready && isShortRelease(order) && (
        <Alert severity="warning">
          {t('order.release.short', { amount: formatUsdt(order.releasableAmount), total: formatUsdt(order.cryptoAmount) })}
        </Alert>
      )}
      <Typography sx={{ fontSize: 13, lineHeight: 1.6, color: tokens.warning }}>
        {t(row.paymentChannel === 'ecpay' ? 'order.release.warningEcpay' : 'order.release.warning')}
      </Typography>
      <FormControlLabel
        control={<Checkbox checked={checked} disabled={!ready || busy} onChange={(e) => setChecked(e.target.checked)} />}
        label={t('order.release.check', { amount: formatUsdt(order.releasableAmount) })}
        slotProps={{ typography: { sx: { fontSize: 14 } } }}
      />
      <ModalActions>
        <SecondaryButton disabled={busy} onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton disabled={!ready || !checked || busy} onClick={release}>{t('order.release.confirm')}</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}
