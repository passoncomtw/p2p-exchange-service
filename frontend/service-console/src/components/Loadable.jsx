import { Suspense } from 'react'
import { CircularProgress, Box } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const Loadable = (Component) => (props) => (
  <Suspense
    fallback={
      <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: '200px' }}>
        <CircularProgress sx={{ color: tokens.primary }} />
      </Box>
    }
  >
    <Component {...props} />
  </Suspense>
)

export default Loadable
