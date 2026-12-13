import { Box, Button } from '@mui/material'
import { tokens, fontFamily } from 'src/theme/tokens'

const pillSx = (selected) => ({
  minHeight: 40,
  px: '14px',
  borderRadius: '20px',
  fontSize: 14,
  gap: '6px',
  border: `1px solid ${selected ? tokens.primaryDeep : tokens.borderStrong}`,
  bgcolor: selected ? tokens.primaryDeep : tokens.bgCard,
  color: selected ? tokens.bgCard : tokens.textPrimary,
  '&:hover': { bgcolor: selected ? tokens.primaryDeep : tokens.bgSubtle },
})

export const FilterTabs = ({ label, value, options, onChange }) => (
  <Box role="tablist" aria-label={label} sx={{ display: 'flex', flexWrap: 'wrap', gap: '8px' }}>
    {options.map((option) => (
      <Button
        key={option.value}
        role="tab"
        aria-selected={option.value === value}
        onClick={() => onChange(option.value)}
        sx={pillSx(option.value === value)}
      >
        {option.label}
        {option.count !== undefined && <Box component="span" sx={{ fontFamily: fontFamily.mono }}>{option.count}</Box>}
      </Button>
    ))}
  </Box>
)
