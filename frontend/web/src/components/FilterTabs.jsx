import { Box, Button } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const pillSx = (selected, selectedColor) => ({
  minHeight: 40,
  px: '14px',
  borderRadius: '20px',
  fontWeight: 400,
  gap: '6px',
  border: `1px solid ${selected ? selectedColor : tokens.borderStrong}`,
  bgcolor: selected ? selectedColor : tokens.bgCard,
  color: selected ? tokens.bgCard : tokens.textPrimary,
  '&:hover': { bgcolor: selected ? selectedColor : tokens.bgSubtle },
})

export const FilterTabs = ({ label, value, options, onChange, selectedColor = tokens.primaryDeep }) => (
  <Box role="tablist" aria-label={label} sx={{ display: 'flex', flexWrap: 'wrap', gap: '8px' }}>
    {options.map((option) => (
      <Button
        key={option.value}
        role="tab"
        aria-selected={option.value === value}
        onClick={() => onChange(option.value)}
        sx={pillSx(option.value === value, selectedColor)}
      >
        {option.label}
        {option.count !== undefined && <span>{option.count}</span>}
      </Button>
    ))}
  </Box>
)
