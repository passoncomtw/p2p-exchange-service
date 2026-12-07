import { tokens, fontFamily } from 'src/theme/tokens'

// 商家後台設計稿與營運後台不同的色彩
export const merchantColors = {
  sidebarBg: '#15191E',
  sidebarActive: '#2B323B',
  sidebarText: '#C7CDD4',
  sidebarTagline: '#B9C0C9',
  badge: '#E8833A',
  quotaRest: '#DDE1DA',
}

export const monoSx = { fontFamily: fontFamily.mono, fontVariantNumeric: 'tabular-nums' }

export const mutedSx = { fontSize: 13, color: tokens.textMuted, lineHeight: 1.6 }
