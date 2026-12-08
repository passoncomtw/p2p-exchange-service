import AppRoutes from 'src/routes'
import { NotificationHandler } from 'src/components/NotificationHandler'
import { GlobalLoading } from 'src/components/GlobalLoading'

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
