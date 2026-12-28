// 設計稿共用元件
import * as React from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Platform,
  RefreshControl,
  ScrollView,
  StyleProp,
  StyleSheet,
  Text,
  TextInput,
  TextInputProps,
  TextStyle,
  TouchableOpacity,
  View,
  ViewStyle,
} from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { useTranslation } from 'react-i18next';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { BackIcon } from '@/components/icons';
import { colors, fonts, fontSize, radius, spacing, textStyles, Tone, toneColors } from '@/theme';

export function DemoStrip() {
  const { t } = useTranslation();
  const insets = useSafeAreaInsets();
  return (
    <View style={[styles.demoStrip, { paddingTop: insets.top + 3 }]}>
      <Text style={styles.demoStripText}>{t('demo.strip')}</Text>
    </View>
  );
}

export function TopBar({ title, onBack }: { title: string; onBack?: () => void }) {
  const navigation = useNavigation();
  return (
    <View style={styles.topBar}>
      <TouchableOpacity
        style={styles.back}
        onPress={onBack ?? (() => navigation.goBack())}
        accessibilityRole="button"
        accessibilityLabel="返回"
      >
        <BackIcon color={colors.textPrimary} />
      </TouchableOpacity>
      <Text style={textStyles.topTitle}>{title}</Text>
    </View>
  );
}

export function Footer({ children, style }: { children: React.ReactNode; style?: ViewStyle }) {
  const insets = useSafeAreaInsets();
  return (
    <View style={[styles.footer, { paddingBottom: Math.max(insets.bottom, spacing.footerBottom) }, style]}>
      {children}
    </View>
  );
}

export function Screen({
  title,
  onBack,
  header,
  footer,
  children,
  refreshing,
  onRefresh,
  style,
  contentStyle,
}: {
  title?: string;
  onBack?: () => void;
  /** 取代預設頂列的自訂區塊 */
  header?: React.ReactNode;
  footer?: React.ReactNode;
  children: React.ReactNode;
  refreshing?: boolean;
  onRefresh?: () => void;
  style?: ViewStyle;
  contentStyle?: ViewStyle;
}) {
  // 轉圈只回應使用者下拉；背景載入時由程式開啟會讓 iOS 頂端留下空白
  const [pulled, setPulled] = React.useState(false);
  if (!refreshing && pulled) setPulled(false);
  const handlePull = () => {
    setPulled(true);
    onRefresh?.();
  };

  return (
    <KeyboardAvoidingView
      style={[styles.screen, style]}
      behavior={Platform.OS === 'ios' ? 'padding' : undefined}
    >
      {title ? <TopBar title={title} onBack={onBack} /> : null}
      {header}
      <ScrollView
        style={styles.flex}
        contentContainerStyle={[styles.body, contentStyle]}
        keyboardShouldPersistTaps="handled"
        refreshControl={
          onRefresh ? <RefreshControl refreshing={pulled && !!refreshing} onRefresh={handlePull} /> : undefined
        }
      >
        {children}
      </ScrollView>
      {footer ? <Footer>{footer}</Footer> : null}
    </KeyboardAvoidingView>
  );
}

/** 分頁畫面的大標題 */
export function Heading({ title, subtitle }: { title: string; subtitle?: string }) {
  return (
    <View style={styles.heading}>
      <Text style={textStyles.screenTitle}>{title}</Text>
      {subtitle ? <Text style={textStyles.subtitle}>{subtitle}</Text> : null}
    </View>
  );
}

export function Card({ children, style }: { children: React.ReactNode; style?: StyleProp<ViewStyle> }) {
  return <View style={[styles.card, style]}>{children}</View>;
}

/** 左標籤、右內容 */
export function Row({
  label,
  value,
  mono,
  size = fontSize.sm,
  labelStyle,
  valueStyle,
}: {
  label: string;
  value: React.ReactNode;
  mono?: boolean;
  size?: number;
  labelStyle?: TextStyle;
  valueStyle?: TextStyle;
}) {
  return (
    <View style={styles.row}>
      <Text style={[textStyles.hint, { fontSize: size }, labelStyle]}>{label}</Text>
      <Text style={[mono ? textStyles.num : textStyles.body, styles.rowValue, { fontSize: size }, valueStyle]}>
        {value}
      </Text>
    </View>
  );
}

export function Num({ children, style, testID }: { children: React.ReactNode; style?: StyleProp<TextStyle>; testID?: string }) {
  return <Text style={[textStyles.num, style]} testID={testID}>{children}</Text>;
}

export function Hint({ children, style }: { children: React.ReactNode; style?: StyleProp<TextStyle> }) {
  return <Text style={[textStyles.hint, style]}>{children}</Text>;
}

export function ErrorText({ children }: { children: React.ReactNode }) {
  return children ? (
    <Text style={[textStyles.error, styles.errorText]} accessibilityRole="alert">
      {children}
    </Text>
  ) : null;
}

export function Bullets({ items, color = colors.textStrong }: { items: string[]; color?: string }) {
  return (
    <View>
      {items.map((item) => (
        <View key={item} style={styles.bullet}>
          <Text style={[styles.bulletText, styles.bulletDot, { color }]}>•</Text>
          <Text style={[styles.bulletText, styles.flex, { color }]}>{item}</Text>
        </View>
      ))}
    </View>
  );
}

export function Chip({ tone, label, style }: { tone: Tone; label: string; style?: ViewStyle }) {
  return (
    <View style={[styles.chip, { backgroundColor: toneColors[tone].bg }, style]}>
      <Text style={[styles.chipText, { color: toneColors[tone].fg }]}>{label}</Text>
    </View>
  );
}

type ButtonVariant = 'primary' | 'outline' | 'dark' | 'demo' | 'text';

export function Button({
  label,
  onPress,
  variant = 'primary',
  disabled,
  dimmed,
  loading,
  style,
  textStyle,
  testID,
}: {
  label: string;
  onPress: () => void;
  variant?: ButtonVariant;
  disabled?: boolean;
  /** 呈現停用外觀但仍可按下 */
  dimmed?: boolean;
  loading?: boolean;
  style?: StyleProp<ViewStyle>;
  textStyle?: TextStyle;
  testID?: string;
}) {
  const primary = variant === 'primary';
  return (
    <TouchableOpacity
      style={[styles.button, buttonStyles[variant], primary && (disabled || dimmed) && styles.buttonDisabled, style]}
      onPress={onPress}
      disabled={disabled || loading}
      accessibilityRole="button"
      accessibilityState={{ disabled: !!disabled }}
      testID={testID}
    >
      {loading ? (
        <ActivityIndicator size="small" color={buttonTextStyles[variant].color} />
      ) : (
        <Text style={[styles.buttonText, buttonTextStyles[variant], textStyle]}>{label}</Text>
      )}
    </TouchableOpacity>
  );
}

/** 輸入框內的小按鈕 */
export function InlineButton({ label, onPress }: { label: string; onPress: () => void }) {
  return (
    <TouchableOpacity style={styles.inlineButton} onPress={onPress} accessibilityRole="button">
      <Text style={styles.inlineButtonText}>{label}</Text>
    </TouchableOpacity>
  );
}

/** 僅供 Demo 的模擬操作區：按鈕並排 */
export function DemoActions({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <View style={styles.demoActions}>
      <Text style={styles.demoText}>{title}</Text>
      <View style={styles.demoRow}>{children}</View>
    </View>
  );
}

export function Segmented<T extends string>({
  options,
  value,
  onChange,
  trackColor = colors.segmentTrack,
  itemHeight = 40,
  testID,
}: {
  options: { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
  trackColor?: string;
  itemHeight?: number;
  /** 各選項的 testID 為 `<testID>-<value>` */
  testID?: string;
}) {
  return (
    <View style={[styles.segmented, { backgroundColor: trackColor }]}>
      {options.map((option) => {
        const on = option.value === value;
        return (
          <TouchableOpacity
            key={option.value}
            style={[styles.segment, { minHeight: itemHeight }, on && styles.segmentOn]}
            onPress={() => onChange(option.value)}
            accessibilityRole="tab"
            accessibilityState={{ selected: on }}
            testID={testID && `${testID}-${option.value}`}
          >
            <Text style={[styles.segmentText, on && styles.segmentTextOn]}>{option.label}</Text>
          </TouchableOpacity>
        );
      })}
    </View>
  );
}

export function Field({
  label,
  right,
  invalid,
  mono,
  boxStyle,
  style,
  prefix,
  ...input
}: TextInputProps & {
  label?: string;
  /** 輸入框左側的固定前綴區塊 */
  prefix?: string;
  right?: React.ReactNode;
  invalid?: boolean;
  mono?: boolean;
  boxStyle?: ViewStyle;
}) {
  return (
    <View style={styles.field}>
      {label ? <Text style={textStyles.label}>{label}</Text> : null}
      <View style={[styles.inputRow, !!prefix && styles.inputRowPrefixed, boxStyle, invalid && styles.inputInvalid]}>
        {prefix ? (
          <View style={styles.prefix}>
            <Text style={styles.prefixText}>{prefix}</Text>
          </View>
        ) : null}
        <TextInput
          style={[styles.input, mono && styles.inputMono, !!prefix && styles.inputPrefixed, style]}
          placeholderTextColor={colors.textPlaceholder}
          autoCapitalize="none"
          autoCorrect={false}
          accessibilityLabel={label}
          {...input}
        />
        {right}
      </View>
    </View>
  );
}

export function Loading() {
  return <ActivityIndicator style={styles.loading} color={colors.primary} />;
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  screen: { flex: 1, backgroundColor: colors.bgContent },
  body: { padding: spacing.xxl, gap: spacing.xl },
  demoStrip: { backgroundColor: colors.warningSoft, paddingBottom: 3, paddingHorizontal: spacing.sm },
  demoStripText: {
    textAlign: 'center',
    color: colors.warning,
    fontSize: fontSize.caption,
    fontFamily: fonts.bold,
  },
  topBar: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    paddingVertical: spacing.lg,
    paddingHorizontal: spacing.sm,
    backgroundColor: colors.bgCard,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderCard,
  },
  back: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  footer: {
    paddingTop: spacing.lg,
    paddingHorizontal: spacing.xxl,
    gap: spacing.sm,
    backgroundColor: colors.bgCard,
    borderTopWidth: 1,
    borderTopColor: colors.borderCard,
  },
  heading: { gap: spacing.xs, paddingHorizontal: spacing.xs, paddingBottom: spacing.xs },
  card: {
    backgroundColor: colors.bgCard,
    borderWidth: 1,
    borderColor: colors.borderCard,
    borderRadius: radius.xl,
    padding: spacing.xxl,
    gap: spacing.md,
  },
  row: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'baseline', gap: spacing.lg },
  rowValue: { flexShrink: 1, textAlign: 'right' },
  errorText: { lineHeight: 19.5 },
  bullet: { flexDirection: 'row' },
  bulletDot: { width: 18, textAlign: 'center' },
  bulletText: { fontFamily: fonts.regular, fontSize: fontSize.sm, lineHeight: 22 },
  chip: {
    alignSelf: 'flex-start',
    justifyContent: 'center',
    height: 22,
    paddingHorizontal: spacing.sm,
    borderRadius: radius.chip,
  },
  chipText: { fontSize: fontSize.xs, fontFamily: fonts.medium },
  button: {
    minHeight: 50,
    borderRadius: radius.lg,
    paddingHorizontal: spacing.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  buttonDisabled: { backgroundColor: colors.primaryDisabled },
  buttonText: { fontSize: fontSize.lg, textAlign: 'center' },
  inlineButton: {
    minHeight: 36,
    paddingHorizontal: spacing.md,
    borderRadius: radius.sm,
    backgroundColor: colors.primarySoft,
    justifyContent: 'center',
  },
  inlineButtonText: { fontFamily: fonts.medium, fontSize: fontSize.sm, color: colors.primary },
  demoActions: { gap: spacing.sm },
  demoRow: { flexDirection: 'row', gap: spacing.sm },
  demoText: { fontFamily: fonts.regular, fontSize: fontSize.xs, color: colors.demo },
  segmented: { flexDirection: 'row', gap: spacing.xs, padding: spacing.xs, borderRadius: radius.md },
  segment: { flex: 1, borderRadius: radius.sm, alignItems: 'center', justifyContent: 'center' },
  segmentOn: { backgroundColor: colors.bgCard },
  segmentText: { fontFamily: fonts.regular, fontSize: fontSize.md, color: colors.textStrong },
  segmentTextOn: { fontFamily: fonts.medium, color: colors.textPrimary },
  field: { gap: 6 },
  inputRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    height: 50,
    borderWidth: 1,
    borderColor: colors.borderInput,
    borderRadius: radius.md,
    paddingHorizontal: spacing.lg,
    backgroundColor: colors.bgCard,
  },
  inputRowPrefixed: { paddingHorizontal: 0, gap: 0, overflow: 'hidden' },
  prefix: {
    alignSelf: 'stretch',
    justifyContent: 'center',
    paddingHorizontal: spacing.lg,
    backgroundColor: colors.bgContent,
    borderRightWidth: 1,
    borderRightColor: colors.borderInput,
  },
  prefixText: { ...textStyles.num, fontSize: fontSize.lg, color: colors.textStrong },
  inputPrefixed: { paddingHorizontal: spacing.lg },
  inputInvalid: { borderColor: colors.danger },
  input: {
    flex: 1,
    alignSelf: 'stretch',
    padding: 0,
    fontFamily: fonts.regular,
    fontSize: fontSize.xl,
    color: colors.textPrimary,
  },
  inputMono: { fontFamily: fonts.mono },
  loading: { marginVertical: 40 },
});

const buttonStyles = StyleSheet.create({
  primary: { backgroundColor: colors.primary },
  outline: { borderWidth: 1, borderColor: colors.borderInput, backgroundColor: colors.bgCard },
  dark: { backgroundColor: colors.bgDark, borderRadius: radius.md },
  demo: {
    flexGrow: 1,
    flexShrink: 1,
    minHeight: 46,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: colors.demoBorder,
    backgroundColor: colors.demoSoft,
  },
  text: { minHeight: 44 },
});

const buttonTextStyles = StyleSheet.create({
  primary: { color: colors.textInverse, fontFamily: fonts.medium },
  outline: { color: colors.textPrimary, fontFamily: fonts.regular },
  dark: { color: colors.textInverse, fontFamily: fonts.medium, fontSize: fontSize.xl },
  demo: { color: colors.demo, fontFamily: fonts.regular, fontSize: fontSize.md },
  text: { color: colors.textStrong, fontFamily: fonts.regular, fontSize: fontSize.md },
});
