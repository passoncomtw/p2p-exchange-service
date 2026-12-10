import { useEffect, useRef } from 'react'
import {
  notificationManager as manager,
  beginPushSetupRun,
  isLatestPushSetupRun,
  isPushSetupRunInvalidated,
} from '@pkg/notifications'
import { navigationRef } from '@/navigation/navigationRef'
import { profileApi } from '@/apis/profileApi'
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
  const unsubscribers = useRef<Array<() => void>>([])

  useEffect(() => {
    if (!isAuthenticated) return

    const run = beginPushSetupRun()
    let cancelled = false

    manager
      .setup()
      .then(async (token) => {
        if (!token) return
        if (cancelled || isPushSetupRunInvalidated(run)) {
          // setup 期間已登出：setup 會重新啟用自動註冊，需再停用一次；已有新一輪登入時交由新一輪處理。
          if (isLatestPushSetupRun(run)) {
            await manager.deactivate().catch((err) => logger.warn('停用推播失敗', err))
          }
          return
        }
        try {
          await profileApi.registerPushToken(token)
          logger.info('Push token 已註冊', { token })
        } catch (err) {
          logger.warn('Push token 註冊失敗', err)
        }
      })
      .catch((err) => logger.warn('取得 push token 失敗', err))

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
      cancelled = true
      unsubscribers.current.forEach((unsub) => unsub())
      unsubscribers.current = []
    }
  }, [isAuthenticated])
}
