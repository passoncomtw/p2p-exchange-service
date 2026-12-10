import { useTranslation } from 'react-i18next'
import { Box, Drawer, IconButton, Typography } from '@mui/material'
import { Close as CloseIcon } from '@mui/icons-material'

export const DetailDrawer = ({ open, title, status, onClose, children, width = 480, titleSx, closeSx, closeIcon = <CloseIcon /> }) => {
  const { t } = useTranslation()

  return (
    <Drawer
      anchor="right"
      open={open}
      onClose={onClose}
      slotProps={{ paper: { role: 'dialog', 'aria-label': title, sx: { width: '100%', maxWidth: width } } }}
    >
      <Box sx={{ p: '24px', display: 'flex', flexDirection: 'column', gap: '18px' }}>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: '12px' }}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
            <Typography component="h2" sx={{ fontSize: 18, fontWeight: 700, ...titleSx }}>{title}</Typography>
            {status}
          </Box>
          <IconButton aria-label={t('common.close')} onClick={onClose} sx={closeSx}>
            {closeIcon}
          </IconButton>
        </Box>
        {children}
      </Box>
    </Drawer>
  )
}
