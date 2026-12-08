import { Box, Button } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const pillSx = (selected) => ({
  minHeight: 40,
  px: '14px',
  borderRadius: '20px',
  fontWeight: 400,
  gap: '6px',
  border: `1px solid ${selected ? tokens.textPrimary : tokens.borderStrong}`,
  bgcolor: selected ? tokens.textPrimary : tokens.bgCard,
  color: selected ? tokens.bgCard : tokens.textPrimary,
  '&:hover': { bgcolor: selected ? tokens.textPrimary : tokens.bgSubtle },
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
        {option.count !== undefined && <span>{option.count}</span>}
      </Button>
    ))}
  </Box>
)
