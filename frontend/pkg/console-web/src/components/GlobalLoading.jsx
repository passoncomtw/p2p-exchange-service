import { useSyncExternalStore } from 'react'
import { Backdrop, CircularProgress } from '@mui/material'
import { requestTracker } from 'console-web/apis/requestTracker'

export function GlobalLoading() {
  const loading = useSyncExternalStore(requestTracker.subscribe, requestTracker.hasPending)

  return (
    <Backdrop open={loading} sx={{ color: '#FFFFFF', zIndex: (theme) => theme.zIndex.modal + 1 }}>
      <CircularProgress color="inherit" />
    </Backdrop>
  )
}
