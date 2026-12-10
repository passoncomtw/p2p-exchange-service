import { Box } from '@mui/material'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'

const pillSx = (selected) => ({
  display: 'inline-flex',
  alignItems: 'center',
  gap: '6px',
  minHeight: 40,
  px: '14px',
  py: 0,
  borderRadius: '20px',
  border: `1px solid ${selected ? tokens.textPrimary : tokens.borderStrong}`,
  bgcolor: selected ? tokens.textPrimary : tokens.bgCard,
  color: selected ? tokens.bgCard : tokens.textPrimary,
  fontFamily: 'inherit',
  fontSize: 14,
  lineHeight: 'normal',
  cursor: 'pointer',
})

export const FilterTabs = ({ label, value, options, onChange }) => (
  <Box role="tablist" aria-label={label} sx={{ display: 'flex', flexWrap: 'wrap', gap: '8px' }}>
    {options.map((option) => (
      <Box
        component="button"
        type="button"
        key={option.value}
        role="tab"
        aria-selected={option.value === value}
        onClick={() => onChange(option.value)}
        sx={pillSx(option.value === value)}
      >
        {option.label} <Box component="span" sx={monoSx}>{option.count}</Box>
      </Box>
    ))}
  </Box>
)
