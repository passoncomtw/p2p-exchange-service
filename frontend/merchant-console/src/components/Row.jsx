import { Box } from '@mui/material'

export const Row = ({ children, sx, ...props }) => (
  <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: '12px', ...sx }} {...props}>
    {children}
  </Box>
)
