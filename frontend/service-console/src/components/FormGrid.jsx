import { Box } from '@mui/material'

export const FormGrid = ({ children, minWidth = 260, rowGap = 18 }) => (
  <Box sx={{ display: 'grid', gridTemplateColumns: `repeat(auto-fit, minmax(min(${minWidth}px, 100%), 1fr))`, columnGap: '18px', rowGap: `${rowGap}px` }}>
    {children}
  </Box>
)
