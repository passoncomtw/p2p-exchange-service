import { useTranslation } from 'react-i18next'
import { Box } from '@mui/material'
import { SecondaryButton } from 'src/components/Buttons'
import { Row } from 'src/components/Row'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'

const WINDOW = 7

// 頁數多時只列出目前頁附近的頁碼
const pageNumbers = (page, pageCount) => {
  const start = Math.max(1, Math.min(page - Math.floor(WINDOW / 2), pageCount - WINDOW + 1))
  return Array.from({ length: Math.min(WINDOW, pageCount) }, (_, index) => start + index)
}

const buttonSx = { minWidth: 40, minHeight: 40, px: '8px', borderRadius: '8px', fontSize: 14 }
const stepSx = { ...buttonSx, px: '12px', '&:disabled': { color: tokens.textDisabled, cursor: 'not-allowed' } }
const currentSx = { ...buttonSx, bgcolor: tokens.textPrimary, color: tokens.bgCard, borderColor: tokens.textPrimary, fontWeight: 600 }

export const Pager = ({ label, page, pageSize, total, onChange }) => {
  const { t } = useTranslation()
  const pageCount = Math.max(1, Math.ceil(total / pageSize))
  const from = (page - 1) * pageSize + 1
  const to = Math.min(page * pageSize, total)

  return (
    <Row component="nav" aria-label={label}>
      <Box component="span" sx={{ fontSize: 13, color: tokens.textSecondary }}>
        {t('common.pageSummary.before')} <Box component="span" sx={monoSx}>{from}–{to}</Box>{' '}
        {t('common.pageSummary.middle')} <Box component="span" sx={monoSx}>{total}</Box>{' '}
        {t('common.pageSummary.after', { size: pageSize })}
      </Box>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
        <SecondaryButton sx={stepSx} disabled={page <= 1} onClick={() => onChange(page - 1)}>{t('common.prevPage')}</SecondaryButton>
        {pageNumbers(page, pageCount).map((number) => (
          <SecondaryButton
            key={number}
            aria-label={t('common.pageNumber', { number })}
            aria-current={number === page ? 'page' : undefined}
            sx={number === page ? currentSx : buttonSx}
            onClick={() => onChange(number)}
          >
            {number}
          </SecondaryButton>
        ))}
        <SecondaryButton sx={stepSx} disabled={page >= pageCount} onClick={() => onChange(page + 1)}>{t('common.nextPage')}</SecondaryButton>
      </Box>
    </Row>
  )
}
