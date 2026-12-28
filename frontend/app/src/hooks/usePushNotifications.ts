import { useEffect, useRef } from 'react'
import { notificationManager as manager } from '@pkg/notifications'
import { navigationRef } from '@/navigation/navigationRef'
import { setupPushRequest } from '@/navigation/store/actions/pushActions'
import { useAppDispatch } from '@/navigation/store/hooks'
import logger from '@pkg/logger'

/** 訂單通知開啟該筆訂單；其餘通知（orderId 為 0）開啟錢包。 */
function openNotificationTarget(orderId: unknown) {
  if (!navigationRef.isReady()) return
  if (Number(orderId) > 0) {
    navigationRef.navigate('OrderDetail', { id: Number(orderId) })
  } else {
    navigationRef.navigate('Tabs', { screen: 'Wallet' })
  }
}

export function usePushNotifications(isAuthenticated: boolean): void {
  const dispatch = useAppDispatch()
  const unsubscribers = useRef<Array<() => void>>([])

  useEffect(() => {
    if (!isAuthenticated) return

    dispatch(setupPushRequest())

    manager.getInitialNotification().then((msg) => {
      if (msg) openNotificationTarget(msg.data?.orderId)
    })

    unsubscribers.current = [
      manager.onMessage((msg) => {
        logger.info('收到推送通知', { title: msg.title, body: msg.body })
      }),
      manager.onNotificationTap((msg) => {
        openNotificationTarget(msg.data?.orderId)
      }),
    ]

    return () => {
      unsubscribers.current.forEach((unsub) => unsub())
      unsubscribers.current = []
    }
  }, [isAuthenticated, dispatch])
}
