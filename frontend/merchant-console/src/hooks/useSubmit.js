import { useRef, useState } from 'react'
import { useDispatch } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/index'
import { pushNotification } from 'console-web/slices/notificationSlice'

// done：成功；rejected：後端明確拒絕（未執行）；unknown：沒有收到回應，無法確認是否已執行
export const SUBMIT_RESULT = { done: 'done', rejected: 'rejected', unknown: 'unknown', ignored: 'ignored' }

// 資金操作送出：進行中忽略重複觸發。401 與 403 code 40302 由全域處理，不重複提示。
// successMessage 可為函式，以 action 的回傳值產生成功訊息
export const useSubmit = () => {
  const dispatch = useDispatch()
  const { t } = useTranslation()
  const [busy, setBusy] = useState(false)
  const inFlight = useRef(false)

  const submit = async (action, successMessage) => {
    if (inFlight.current) return SUBMIT_RESULT.ignored
    inFlight.current = true
    setBusy(true)
    try {
      const value = await action()
      const message = typeof successMessage === 'function' ? successMessage(value) : successMessage
      dispatch(pushNotification({ type: 'success', message }))
      return SUBMIT_RESULT.done
    } catch (error) {
      if (!error.response) {
        dispatch(pushNotification({ type: 'error', message: t('common.unknownResult') }))
        return SUBMIT_RESULT.unknown
      }
      if (!isHandledGlobally(error)) {
        dispatch(pushNotification({ type: 'error', message: apiErrorMessage(error, t('common.actionFailed')) }))
      }
      return SUBMIT_RESULT.rejected
    } finally {
      inFlight.current = false
      setBusy(false)
    }
  }

  return { busy, submit }
}
