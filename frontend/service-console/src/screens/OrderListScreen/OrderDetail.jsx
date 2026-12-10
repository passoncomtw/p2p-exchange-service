import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch, useSelector } from 'react-redux'
import { Alert, Button } from '@mui/material'
import { ordersApi } from 'src/apis/orders'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { OrderDrawer } from 'src/components/OrderDrawer'
import { selectRole, usePermission } from 'src/hooks/usePermission'
import { useRequest } from 'console-web/hooks/useRequest'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { canForceCancelOrder, LEVEL } from 'src/utils/permissions'
import { ForceCancelOrderDialog } from './ForceCancelOrderDialog'
import { toOrderView } from './toOrderView'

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
        {canRemind && data?.releaseOverdue && (
          <Button variant="outlined" color="inherit" disabled={reminding || loading} onClick={remind}>
            {t('order.action.notifyMerchant')}
          </Button>
        )}
        {canForceCancel && data?.status === 'matched' && (
          <Button variant="outlined" color="error" disabled={loading} onClick={() => setCancelling(true)}>
            {t('order.action.forceCancel')}
          </Button>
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
