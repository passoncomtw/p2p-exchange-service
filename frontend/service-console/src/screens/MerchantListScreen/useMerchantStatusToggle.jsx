import { useState } from 'react'
import { useDispatch } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { merchantsApi } from 'src/apis/merchants'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { pushNotification } from 'console-web/slices/notificationSlice'

export const SUSPENDED = 'suspended'

const ACTIONS = {
  suspend: { request: merchantsApi.suspend, successKey: 'merchant.notice.suspended' },
  resume: { request: merchantsApi.resume, successKey: 'merchant.notice.resumed' },
}

// 依設計稿，待啟用的商家不提供停權
export const canToggleStatus = (merchant) => merchant.status !== 'pending'

export const toggleActionOf = (merchant) => (merchant.status === SUSPENDED ? 'resume' : 'suspend')

// 商家停權與解除停權：列表與詳情共用，依設計稿直接執行
export const useMerchantStatusToggle = (onDone) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [busy, setBusy] = useState(false)

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  // 後端錯誤顯示後端訊息；401/403 由全域處理
  const run = async (merchant) => {
    const { request, successKey } = ACTIONS[toggleActionOf(merchant)]
    setBusy(true)
    try {
      await request(merchant.id)
      notify('success', t(successKey, { name: merchant.name }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      setBusy(false)
      onDone()
    }
  }

  return { busy, run }
}
