import { Platform } from 'react-native';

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

// ── v1 畫面色票（依核准設計稿，App 專用） ──────────────────────────────
export const colors = {
  primary: '#1C46C8',
  primaryDisabled: '#A9B4D6',
  primarySoft: '#E8EDFB',

  bgContent: '#F4F5F2',
  bgCard: '#FFFFFF',
  bgMuted: '#EEF0EC',

  textPrimary: '#15191E',
  textStrong: '#4A525C',
  textSecondary: '#5B636D',
  textPlaceholder: '#9AA1A9',

  borderInput: '#C9CDC6',
  borderCard: '#E2E4E0',
  borderSoft: '#EEF0EC',

  success: '#0B6B3E',
  successSoft: '#E3F3EA',
  warning: '#8A4200',
  warningSoft: '#FDF0E1',
  danger: '#B42318',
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

export const monoFont = Platform.select({ ios: 'Menlo', default: 'monospace' });

export default theme;

