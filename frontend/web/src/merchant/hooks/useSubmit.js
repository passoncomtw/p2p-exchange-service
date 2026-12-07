import { useRef, useState } from 'react'
import { useDispatch } from 'react-redux'
import { pushNotification } from 'src/slices/notificationSlice'

const UNKNOWN_RESULT = '無法確認是否已送出，請先重新整理核對紀錄，再決定是否重試'

// 資金操作送出：進行中忽略重複觸發
export const useSubmit = () => {
  const dispatch = useDispatch()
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
      const message = error.response ? error.response.data?.message ?? '操作失敗' : UNKNOWN_RESULT
      dispatch(pushNotification({ type: 'error', message }))
      return false
    } finally {
      inFlight.current = false
      setBusy(false)
    }
  }

  return { busy, submit }
}
