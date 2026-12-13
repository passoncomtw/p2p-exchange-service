import AppRoutes from 'src/routes'
import { NotificationHandler } from 'console-web/components/NotificationHandler'
import { GlobalLoading } from 'console-web/components/GlobalLoading'

function App() {
  return (
    <>
      <NotificationHandler />
      <GlobalLoading />
      <AppRoutes />
    </>
  )
}

export default App
