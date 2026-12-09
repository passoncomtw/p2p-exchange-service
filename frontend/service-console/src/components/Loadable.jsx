import { Suspense } from 'react'
import { PageLoading } from 'src/components/PageLoading'

const Loadable = (Component) => (props) => (
  <Suspense fallback={<PageLoading />}>
    <Component {...props} />
  </Suspense>
)

export default Loadable
