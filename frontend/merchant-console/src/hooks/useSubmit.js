import { useRef, useState } from 'react'
import { useDispatch } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { pushNotification } from 'src/slices/notificationSlice'

// 資金操作送出：進行中忽略重複觸發
export const useSubmit = () => {
  const dispatch = useDispatch()
  const { t } = useTranslation()
  const [busy, setBusy] = useState(false)
  const inFlight = useRef(false)

  const submit = async (action, successMessage) => {
    if (inFlight.current) return false
    inFlight.current = true
    setBusy(true)
    try {
      await action()
      dispatch(pushNotification({ type: 'success', message: successMessage }))
      return true
    } catch (error) {
      const message = error.response ? error.response.data?.message ?? t('common.actionFailed') : t('common.unknownResult')
      dispatch(pushNotification({ type: 'error', message }))
      return false
    } finally {
      inFlight.current = false
      setBusy(false)
    }
  }

  return { busy, submit }
}
