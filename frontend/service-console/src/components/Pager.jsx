import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { tokens } from 'src/theme/tokens'

export const Pager = ({ page, hasNext, onChange, summary }) => {
  const { t } = useTranslation()

  return (
    <Box component="nav" sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
      <Typography sx={{ fontSize: 13, color: tokens.textSecondary }}>
        {summary ?? t('common.page', { page })}
      </Typography>
      <Box sx={{ display: 'flex', gap: '6px' }}>
        <Button variant="outlined" color="inherit" disabled={page <= 1} onClick={() => onChange(page - 1)}>
          {t('common.prevPage')}
        </Button>
        <Button variant="outlined" color="inherit" disabled={!hasNext} onClick={() => onChange(page + 1)}>
          {t('common.nextPage')}
        </Button>
      </Box>
    </Box>
  )
}
