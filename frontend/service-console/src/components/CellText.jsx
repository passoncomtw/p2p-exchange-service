import { Box } from '@mui/material'
import { tokens, fontFamily } from 'src/theme/tokens'

const textOf = (sx) => ({ children }) => <Box component="span" sx={sx}>{children}</Box>

// 表格與詳情內的文字樣式
export const SmallText = textOf({ fontSize: 13 })
export const SecondaryText = textOf({ fontSize: 13, color: tokens.textSecondary })
export const MutedText = textOf({ fontSize: 13, color: tokens.textMuted })
export const StrongText = textOf({ fontWeight: 600 })
export const MonoText = textOf({ fontFamily: fontFamily.mono })
