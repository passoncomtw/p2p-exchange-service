import { NotificationManager } from '@frontend-pkg/notifications'
import { ExpoNotificationProvider } from './ExpoNotificationProvider'

export { ExpoNotificationProvider }
export {
  beginPushSetupRun,
  invalidatePushSetupRuns,
  isLatestPushSetupRun,
  isPushSetupRunInvalidated,
} from './pushSetupRuns'

/** App 共用的推播管理器：登入時由 usePushNotifications 啟用，登出時由 logoutSaga 停用。 */
export const notificationManager = new NotificationManager(new ExpoNotificationProvider())
