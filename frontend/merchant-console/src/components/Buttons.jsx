import { Button } from '@mui/material'
import { tokens } from 'src/theme/tokens'

export const buttonSx = { minHeight: 44, px: '18px', fontSize: 15, fontWeight: 500, whiteSpace: 'nowrap' }

export const PrimaryButton = ({ sx, ...props }) => (
  <Button variant="contained" sx={{ ...buttonSx, ...sx }} {...props} />
)

export const SecondaryButton = ({ sx, ...props }) => (
  <Button variant="outlined" color="inherit" sx={{ ...buttonSx, fontWeight: 400, borderColor: tokens.borderStrong, bgcolor: tokens.bgCard, ...sx }} {...props} />
)
