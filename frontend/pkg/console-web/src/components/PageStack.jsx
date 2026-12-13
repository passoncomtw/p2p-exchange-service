import { Box } from '@mui/material'

export const PageStack = ({ children }) => (
  <Box sx={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>{children}</Box>
)
