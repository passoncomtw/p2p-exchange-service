import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch, useSelector } from 'react-redux'
import { Alert, Box, Button } from '@mui/material'
import { ordersApi } from 'src/apis/orders'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { selectRole, usePermission } from 'src/hooks/usePermission'
import { useRequest } from 'console-web/hooks/useRequest'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { canForceCancelOrder, LEVEL } from 'src/utils/permissions'
import { ForceCancelOrderDialog } from './ForceCancelOrderDialog'
import { toOrderView } from './toOrderView'
import { OrderDrawer } from './OrderDrawer'
import { tokens } from 'src/theme/tokens'

const actionSx = { flex: '1 1 180px', minHeight: 46, fontSize: 14 }
// 後端強制取消只接受 matched
const FORCE_CANCELLABLE_STATUSES = ['matched']

// 操作按鈕只依詳情端點的最新資料決定，列表列僅作為載入前的顯示
export const OrderDetail = ({ row, onClose, onChanged }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const { data, loading, error, reload } = useRequest(useCallback(() => ordersApi.detail(row.id), [row.id]))
  const [reminding, setReminding] = useState(false)
  const [cancelling, setCancelling] = useState(false)
  const canRemind = usePermission('orders') === LEVEL.full
  const canForceCancel = canForceCancelOrder(useSelector(selectRole))
  const order = data ? toOrderView(data) : row
  const showRemind = canRemind && data?.releaseOverdue
  const showForceCancel = canForceCancel && FORCE_CANCELLABLE_STATUSES.includes(data?.status)

  const refresh = () => {
    reload()
    onChanged()
  }

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  const remind = async () => {
    setReminding(true)
    try {
      await ordersApi.remind(row.id)
      notify('success', t('order.reminded'))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      setReminding(false)
      refresh()
    }
  }

  return (
    <>
      <OrderDrawer order={order} onClose={onClose}>
        {error && <Alert severity="error">{t('common.loadFailed')}</Alert>}
        {(showRemind || showForceCancel) && (
          <Box component="section" sx={{ display: 'flex', flexWrap: 'wrap', gap: '10px', pt: '16px', borderTop: `1px solid ${tokens.bgSubtle}` }}>
            {showRemind && (
              <Button variant="outlined" color="inherit" sx={actionSx} disabled={reminding || loading} onClick={remind}>
                {t('order.action.notifyMerchant')}
              </Button>
            )}
            {showForceCancel && (
              <Button variant="outlined" color="error" sx={actionSx} disabled={loading} onClick={() => setCancelling(true)}>
                {t(`order.action.forceCancel.${order.side}`)}
              </Button>
            )}
          </Box>
        )}
      </OrderDrawer>
      {cancelling && (
        <ForceCancelOrderDialog
          order={order}
          onClose={() => setCancelling(false)}
          onDone={() => { setCancelling(false); refresh() }}
        />
      )}
    </>
  )
}
