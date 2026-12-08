/**
 * 應用主題配置
 * 極簡風格 - 五個基礎顏色系統
 */

export const theme = {
  /**
   * 1. Primary - 主色（黃色）
   * 用於：主要按鈕、頂部導航欄、重要操作
   */
  primary: '#FFC107',

  /**
   * 2. Secondary - 次要色（黑色）
   * 用於：次要按鈕、標題文字、重要資訊
   */
  secondary: '#000000',

  /**
   * 3. Background - 背景色系
   */
  background: {
    primary: '#FFFFFF',    // 主背景（白色）
    secondary: '#F5F5F5',  // 次要背景（淺灰）
    tertiary: '#FAFAFA',   // 第三背景（極淺灰）
  },

  /**
   * 4. Text - 文字色系
   */
  text: {
    primary: '#000000',    // 主要文字（黑色）
    secondary: '#666666',  // 次要文字（深灰）
    tertiary: '#999999',   // 第三文字（灰色）
    placeholder: '#CCCCCC', // 佔位符（淺灰）
  },

  /**
   * 5. Border - 邊框色系
   */
  border: {
    light: '#F0F0F0',      // 淺邊框
    default: '#E5E5E5',    // 預設邊框
    dark: '#CCCCCC',       // 深邊框
  },

  /**
   * 狀態顏色（額外但必要）
   */
  status: {
    success: '#4CAF50',    // 成功（綠色）
    error: '#F44336',      // 錯誤（紅色）
    warning: '#FF9800',    // 警告（橙色）
    info: '#2196F3',       // 資訊（藍色）
  },

  /**
   * 常用間距
   */
  spacing: {
    xs: 4,
    sm: 8,
    md: 12,
    lg: 16,
    xl: 24,
    xxl: 32,
  },

  /**
   * 字體大小
   */
  fontSize: {
    xs: 11,
    sm: 12,
    md: 14,
    lg: 16,
    xl: 18,
    xxl: 20,
    xxxl: 24,
  },

  /**
   * 圓角
   */
  radius: {
    sm: 4,
    md: 6,
    lg: 8,
    xl: 12,
    xxl: 24,
    round: 999,
  },

  /**
   * 陰影
   */
  shadow: {
    light: {
      shadowColor: '#000',
      shadowOffset: { width: 0, height: 1 },
      shadowOpacity: 0.05,
      shadowRadius: 2,
      elevation: 1,
    },
    default: {
      shadowColor: '#000',
      shadowOffset: { width: 0, height: 2 },
      shadowOpacity: 0.05,
      shadowRadius: 4,
      elevation: 2,
    },
    heavy: {
      shadowColor: '#000',
      shadowOffset: { width: 0, height: 4 },
      shadowOpacity: 0.1,
      shadowRadius: 8,
      elevation: 4,
    },
  },
} as const;

/**
 * 通用樣式
 */
export const commonStyles = {
  // 容器
  container: {
    flex: 1,
    backgroundColor: theme.background.secondary,
  },

  // 頂部導航欄（黃色）
  header: {
    backgroundColor: theme.primary,
    paddingHorizontal: theme.spacing.lg,
    paddingTop: 60,
    paddingBottom: theme.spacing.lg,
  },

  headerTitle: {
    fontSize: theme.fontSize.xl,
    fontWeight: '600' as const,
    color: theme.secondary,
  },

  // 卡片
  card: {
    backgroundColor: theme.background.primary,
    borderRadius: theme.radius.xl,
    padding: theme.spacing.lg,
    ...theme.shadow.default,
  },

  // 輸入框
  input: {
    borderWidth: 1,
    borderColor: theme.border.default,
    borderRadius: theme.radius.lg,
    paddingHorizontal: theme.spacing.md,
    height: 48,
    fontSize: theme.fontSize.lg,
    color: theme.text.primary,
    backgroundColor: theme.background.primary,
  },

  // 主要按鈕（黃色）
  buttonPrimary: {
    backgroundColor: theme.primary,
    height: 48,
    borderRadius: theme.radius.xxl,
    alignItems: 'center' as const,
    justifyContent: 'center' as const,
  },

  buttonPrimaryText: {
    fontSize: theme.fontSize.lg,
    fontWeight: '600' as const,
    color: theme.background.primary,
  },

  // 次要按鈕（黑色）
  buttonSecondary: {
    backgroundColor: theme.secondary,
    height: 48,
    borderRadius: theme.radius.xxl,
    alignItems: 'center' as const,
    justifyContent: 'center' as const,
  },

  buttonSecondaryText: {
    fontSize: theme.fontSize.lg,
    fontWeight: '600' as const,
    color: theme.background.primary,
  },

  // 區塊
  section: {
    backgroundColor: theme.background.primary,
    padding: theme.spacing.lg,
    marginBottom: 1,
  },

  // 標籤
  label: {
    fontSize: theme.fontSize.md,
    color: theme.text.primary,
    marginBottom: theme.spacing.md,
  },

  // 提示文字
  hint: {
    fontSize: theme.fontSize.sm,
    color: theme.text.tertiary,
    marginTop: theme.spacing.sm,
  },

  // 錯誤文字
  error: {
    fontSize: theme.fontSize.sm,
    color: theme.status.error,
    marginTop: theme.spacing.sm,
  },
};

// ── v1 設計 token（依核准設計稿 Main.dc.html，App 專用） ─────────────────
export const colors = {
  primary: '#1C46C8',
  primaryDisabled: '#A9B4D6',
  primarySoft: '#E8EDFB',

  bgContent: '#F4F5F2',
  bgCard: '#FFFFFF',
  bgMuted: '#EEF0EC',
  bgSubtle: '#FBFBF9',
  bgDark: '#15191E',
  segmentTrack: '#E6E8E3',
  segmentTrackAlt: '#E8EAE5',

  textPrimary: '#15191E',
  textStrong: '#4A525C',
  textSecondary: '#5B636D',
  textPlaceholder: '#9AA1A9',
  textOnDark: '#B9C0C9',
  textInverse: '#FFFFFF',

  borderInput: '#C9CDC6',
  borderCard: '#E2E4E0',
  borderSoft: '#EEF0EC',
  borderStrong: '#D5D9D2',
  borderDashed: '#9AA1A9',
  borderOnDark: '#2E353E',
  borderButtonOnDark: '#4A525C',

  success: '#0B6B3E',
  successSoft: '#E3F3EA',
  warning: '#8A4200',
  warningStrong: '#7A3A00',
  warningDeep: '#4A2600',
  warningSoft: '#FDF0E1',
  warningBorder: '#F0D3B0',
  danger: '#B42318',
  dangerStrong: '#8F1D14',
  dangerSoft: '#FBE9E7',

  // 原型 / Demo 模擬操作
  demo: '#4B2E99',
  demoSoft: '#F4F0FC',
  demoBorder: '#8A6BD1',
} as const;

export type Tone = 'warning' | 'info' | 'success' | 'muted' | 'danger';

export const toneColors: Record<Tone, { bg: string; fg: string }> = {
  warning: { bg: colors.warningSoft, fg: colors.warning },
  info: { bg: colors.primarySoft, fg: colors.primary },
  success: { bg: colors.successSoft, fg: colors.success },
  muted: { bg: colors.bgMuted, fg: colors.textStrong },
  danger: { bg: colors.dangerSoft, fg: colors.danger },
};

export const spacing = {
  xxs: 2,
  xs: 4,
  sm: 8,
  md: 10,
  lg: 12,
  xl: 14,
  xxl: 16,
  xxxl: 20,
  footerBottom: 24,
  tabScreenTop: 28,
} as const;

export const radius = { chip: 6, sm: 8, md: 10, lg: 12, xl: 14, xxl: 16 } as const;

export const fontSize = {
  caption: 11,
  xs: 12,
  sm: 13,
  md: 14,
  lg: 15,
  xl: 16,
  title: 17,
  num: 18,
  heading: 20,
  price: 22,
  display: 24,
  numLg: 26,
  numXl: 28,
  numXxl: 30,
  numHero: 32,
  numPay: 34,
} as const;

/** 字型檔，由 App 啟動時載入 */
export const fontAssets = {
  NotoSansTC_400Regular: require('@expo-google-fonts/noto-sans-tc/400Regular/NotoSansTC_400Regular.ttf'),
  NotoSansTC_500Medium: require('@expo-google-fonts/noto-sans-tc/500Medium/NotoSansTC_500Medium.ttf'),
  NotoSansTC_700Bold: require('@expo-google-fonts/noto-sans-tc/700Bold/NotoSansTC_700Bold.ttf'),
  IBMPlexMono_500Medium: require('@expo-google-fonts/ibm-plex-mono/500Medium/IBMPlexMono_500Medium.ttf'),
  IBMPlexMono_600SemiBold: require('@expo-google-fonts/ibm-plex-mono/600SemiBold/IBMPlexMono_600SemiBold.ttf'),
};

// 自訂字型以 fontFamily 區分字重，不可再搭配 fontWeight
export const fonts = {
  regular: 'NotoSansTC_400Regular',
  medium: 'NotoSansTC_500Medium',
  bold: 'NotoSansTC_700Bold',
  mono: 'IBMPlexMono_500Medium',
  monoBold: 'IBMPlexMono_600SemiBold',
} as const;

const sans = (size: number, color: string = colors.textPrimary) =>
  ({ fontFamily: fonts.regular, fontSize: size, color }) as const;

export const textStyles = {
  screenTitle: { fontFamily: fonts.bold, fontSize: fontSize.display, color: colors.textPrimary },
  topTitle: { fontFamily: fonts.medium, fontSize: fontSize.title, color: colors.textPrimary },
  resultTitle: { fontFamily: fonts.bold, fontSize: fontSize.heading, color: colors.textPrimary },
  label: { fontFamily: fonts.medium, fontSize: fontSize.md, color: colors.textPrimary },
  itemTitle: { fontFamily: fonts.medium, fontSize: fontSize.lg, color: colors.textPrimary },
  body: sans(fontSize.md),
  bodyLg: sans(fontSize.lg),
  subtitle: sans(fontSize.md, colors.textSecondary),
  small: sans(fontSize.sm),
  hint: sans(fontSize.sm, colors.textSecondary),
  caption: sans(fontSize.xs, colors.textSecondary),
  error: sans(fontSize.sm, colors.danger),
  num: { fontFamily: fonts.mono, color: colors.textPrimary, fontVariant: ['tabular-nums' as const] },
  numBold: { fontFamily: fonts.monoBold, color: colors.textPrimary, fontVariant: ['tabular-nums' as const] },
};

export default theme;

