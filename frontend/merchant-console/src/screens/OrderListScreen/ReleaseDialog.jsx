import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Box } from '@mui/material'
import { ordersApi } from 'src/apis/orders'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { Modal, ModalActions } from 'src/components/Modal'
import { SummaryList } from 'src/components/SummaryList'
import { useRequest } from 'console-web/hooks/useRequest'
import { useSubmit } from 'src/hooks/useSubmit'
import { tokens } from 'src/theme/tokens'
import { formatUsdt } from 'src/utils/money'
import { canRelease, flowKey, formatTwdAmount, withUnit } from './orderFields'

// 放行不可撤回：顯示與勾選的金額一律取自開啟視窗時重新查詢的訂單詳情
export const ReleaseDialog = ({ order: row, onClose, onDone }) => {
  const { t } = useTranslation()
  const [checked, setChecked] = useState(false)
  const { busy, submit } = useSubmit()
  const { data, error } = useRequest(useCallback(() => ordersApi.get(row.id), [row.id]))
  const order = data ?? {}
  const ready = Boolean(data) && canRelease(data) && data.releasableAmount != null
  const type = row.listingType

  const release = async () => {
    await submit(() => ordersApi.confirm(row.id), t('order.released'))
    onDone()
  }

  return (
    <Modal title={t('order.release.title')} maxWidth={480} gap="16px" onClose={busy ? undefined : onClose}>
      {error && <Alert severity="error">{t('common.loadFailed')}</Alert>}
      <SummaryList
        items={[
          { label: t('order.field.listingType'), value: t(`common.type.${type}`) },
          { label: t('order.release.fiat'), value: formatTwdAmount(order.fiatAmount), mono: true },
          { label: t('order.release.amount'), value: withUnit(order.releasableAmount), mono: true, bold: true },
          { label: t('order.field.flow'), value: t(flowKey(row)) },
          { label: t('order.column.orderNo'), value: row.orderNo, mono: true },
        ]}
      />
      <Box component="p" sx={{ m: 0, fontSize: 13, lineHeight: 1.6, color: tokens.warning }}>{t(`order.release.warning.${type}`)}</Box>
      <Box component="label" sx={{ display: 'flex', gap: '10px', alignItems: 'flex-start', fontSize: 14, lineHeight: 1.5, cursor: 'pointer' }}>
        <Box component="input" type="checkbox" checked={checked} disabled={!ready || busy} onChange={(e) => setChecked(e.target.checked)} sx={{ width: 20, height: 20, m: '1px 0 0', flexShrink: 0 }} />
        <span>{t(`order.release.check.${type}`, { amount: formatUsdt(order.releasableAmount) })}</span>
      </Box>
      <ModalActions>
        <SecondaryButton disabled={busy} onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton disabled={!ready || !checked || busy} onClick={release}>{t('order.release.confirm')}</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}
