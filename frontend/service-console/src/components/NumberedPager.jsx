import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const WINDOW = 2

// 目前頁前後各 WINDOW 頁，加上第一頁與最後一頁；中間跳過的以省略號表示
const pageItems = (page, pageCount) => {
  const pages = new Set([1, pageCount])
  for (let p = page - WINDOW; p <= page + WINDOW; p += 1) if (p >= 1 && p <= pageCount) pages.add(p)
  const sorted = [...pages].sort((a, b) => a - b)
  return sorted.flatMap((p, index) => (index > 0 && p - sorted[index - 1] > 1 ? ['gap', p] : [p]))
}

const buttonSx = { minHeight: 40, px: '12px', fontSize: 14, borderRadius: '8px' }

const pageSx = (current) => ({
  ...buttonSx,
  minWidth: 40,
  px: '8px',
  ...(current && { bgcolor: tokens.primaryDeep, borderColor: tokens.primaryDeep, color: tokens.bgCard, fontWeight: 600, '&:hover': { bgcolor: tokens.primaryDeep } }),
})

export const NumberedPager = ({ label, page, pageCount, onChange, summary }) => {
  const { t } = useTranslation()
  const lastPage = Math.max(1, pageCount)

  return (
    <Box component="nav" aria-label={label} sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
      <Typography sx={{ fontSize: 13, color: tokens.textSecondary }}>{summary}</Typography>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '6px' }}>
        <Button variant="outlined" color="inherit" sx={buttonSx} disabled={page <= 1} onClick={() => onChange(page - 1)}>{t('common.prevPage')}</Button>
        {pageItems(page, lastPage).map((item, index) => (item === 'gap'
          ? <Typography key={`gap-${index}`} component="span" sx={{ px: '4px', color: tokens.textMuted }}>…</Typography>
          : (
            <Button
              key={item}
              variant="outlined"
              color="inherit"
              aria-label={t('common.page', { page: item })}
              aria-current={item === page ? 'page' : undefined}
              onClick={() => onChange(item)}
              sx={pageSx(item === page)}
            >
              {item}
            </Button>
          )))}
        <Button variant="outlined" color="inherit" sx={buttonSx} disabled={page >= lastPage} onClick={() => onChange(page + 1)}>{t('common.nextPage')}</Button>
      </Box>
    </Box>
  )
}
