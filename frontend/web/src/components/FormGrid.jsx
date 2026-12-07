import { Box } from '@mui/material'

export const FormGrid = ({ children, minWidth = 260 }) => (
  <Box sx={{ display: 'grid', gridTemplateColumns: `repeat(auto-fit, minmax(min(${minWidth}px, 100%), 1fr))`, gap: '18px' }}>
    {children}
  </Box>
)
