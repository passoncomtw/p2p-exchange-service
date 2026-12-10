import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const buttonSx = { minHeight: 40, px: '12px', fontSize: 14 }

// 只有一頁時不顯示
export const Pager = ({ page, hasNext, onChange }) => {
  const { t } = useTranslation()
  if (page <= 1 && !hasNext) return null

  return (
    <Box component="nav" sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
      <Typography sx={{ fontSize: 13, color: tokens.textSecondary }}>{t('common.page', { page })}</Typography>
      <Box sx={{ display: 'flex', gap: '6px' }}>
        <Button variant="outlined" color="inherit" sx={buttonSx} disabled={page <= 1} onClick={() => onChange(page - 1)}>
          {t('common.prevPage')}
        </Button>
        <Button variant="outlined" color="inherit" sx={buttonSx} disabled={!hasNext} onClick={() => onChange(page + 1)}>
          {t('common.nextPage')}
        </Button>
      </Box>
    </Box>
  )
}
