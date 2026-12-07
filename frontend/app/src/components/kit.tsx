// 設計稿共用元件
import * as React from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Platform,
  RefreshControl,
  ScrollView,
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
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { IconSymbol } from '@/components/ui/IconSymbol';
import { colors, monoFont, Tone, toneColors } from '@/theme';

export function DemoStrip() {
  const insets = useSafeAreaInsets();
  return (
    <View style={[styles.demoStrip, { paddingTop: insets.top + 3 }]}>
      <Text style={styles.demoStripText}>Demo 版本：測試鏈與測試環境，不收真實款項</Text>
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
        <IconSymbol name="chevron-back" size={22} color={colors.textPrimary} />
      </TouchableOpacity>
      <Text style={styles.topTitle}>{title}</Text>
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
}: {
  title?: string;
  onBack?: () => void;
  header?: React.ReactNode;
  footer?: React.ReactNode;
  children: React.ReactNode;
  refreshing?: boolean;
  onRefresh?: () => void;
}) {
  const insets = useSafeAreaInsets();
  return (
    <KeyboardAvoidingView style={styles.screen} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      {title ? <TopBar title={title} onBack={onBack} /> : null}
      {header}
      <ScrollView
        style={styles.flex}
        contentContainerStyle={styles.body}
        keyboardShouldPersistTaps="handled"
        refreshControl={
          onRefresh ? <RefreshControl refreshing={!!refreshing} onRefresh={onRefresh} /> : undefined
        }
      >
        {children}
      </ScrollView>
      {footer ? (
        <View style={[styles.footer, { paddingBottom: Math.max(insets.bottom, 12) }]}>{footer}</View>
      ) : null}
    </KeyboardAvoidingView>
  );
}

export function Heading({ title, subtitle }: { title: string; subtitle?: string }) {
  return (
    <View style={styles.heading}>
      <Text style={styles.headingTitle}>{title}</Text>
      {subtitle ? <Text style={styles.hint}>{subtitle}</Text> : null}
    </View>
  );
}

export function Card({ title, children, style }: { title?: string; children: React.ReactNode; style?: ViewStyle }) {
  return (
    <View style={[styles.card, style]}>
      {title ? <Text style={styles.cardTitle}>{title}</Text> : null}
      {children}
    </View>
  );
}

export function Row({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <View style={styles.row}>
      <Text style={styles.hint}>{label}</Text>
      <Text style={[styles.rowValue, mono && styles.mono]}>{value}</Text>
    </View>
  );
}

export function Num({ children, style }: { children: React.ReactNode; style?: TextStyle }) {
  return <Text style={[styles.num, style]}>{children}</Text>;
}

export function Hint({ children, style }: { children: React.ReactNode; style?: TextStyle }) {
  return <Text style={[styles.hint, style]}>{children}</Text>;
}

export function ErrorText({ children }: { children: React.ReactNode }) {
  return children ? (
    <Text style={styles.error} accessibilityRole="alert">
      {children}
    </Text>
  ) : null;
}

export function Chip({ tone, label }: { tone: Tone; label: string }) {
  return (
    <View style={[styles.chip, { backgroundColor: toneColors[tone].bg }]}>
      <Text style={[styles.chipText, { color: toneColors[tone].fg }]}>{label}</Text>
    </View>
  );
}

export function Button({
  label,
  onPress,
  variant = 'primary',
  disabled,
  loading,
  style,
}: {
  label: string;
  onPress: () => void;
  variant?: 'primary' | 'outline' | 'danger' | 'demo' | 'text';
  disabled?: boolean;
  loading?: boolean;
  style?: ViewStyle;
}) {
  const primary = variant === 'primary';
  return (
    <TouchableOpacity
      style={[styles.button, buttonStyles[variant], primary && disabled && styles.buttonDisabled, style]}
      onPress={onPress}
      disabled={disabled || loading}
      accessibilityRole="button"
      accessibilityState={{ disabled: !!disabled }}
    >
      {loading ? (
        <ActivityIndicator size="small" color={primary ? colors.bgCard : colors.primary} />
      ) : (
        <Text style={[styles.buttonText, buttonTextStyles[variant]]}>{label}</Text>
      )}
    </TouchableOpacity>
  );
}

/** 僅供 Demo 的模擬操作區 */
export function DemoActions({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <View style={styles.demoBox}>
      <Text style={styles.demoText}>{title}</Text>
      {children}
    </View>
  );
}

export function Segmented<T extends string>({
  options,
  value,
  onChange,
}: {
  options: { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
}) {
  return (
    <View style={styles.segmented}>
      {options.map((option) => {
        const on = option.value === value;
        return (
          <TouchableOpacity
            key={option.value}
            style={[styles.segment, on && styles.segmentOn]}
            onPress={() => onChange(option.value)}
            accessibilityRole="tab"
            accessibilityState={{ selected: on }}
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
  ...input
}: TextInputProps & { label: string; right?: React.ReactNode; invalid?: boolean }) {
  return (
    <View style={styles.field}>
      <Text style={styles.label}>{label}</Text>
      <View style={[styles.inputRow, invalid && styles.inputInvalid]}>
        <TextInput
          style={styles.input}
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
  body: { padding: 16, gap: 14 },
  demoStrip: { backgroundColor: colors.warningSoft, paddingBottom: 3, paddingHorizontal: 8 },
  demoStripText: { textAlign: 'center', color: colors.warning, fontSize: 11, fontWeight: '600' },
  topBar: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingVertical: 6,
    paddingHorizontal: 8,
    backgroundColor: colors.bgCard,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderCard,
  },
  back: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  topTitle: { fontSize: 17, fontWeight: '500', color: colors.textPrimary },
  footer: {
    paddingTop: 12,
    paddingHorizontal: 16,
    gap: 8,
    backgroundColor: colors.bgCard,
    borderTopWidth: 1,
    borderTopColor: colors.borderCard,
  },
  heading: { gap: 4, paddingHorizontal: 4, paddingTop: 12 },
  headingTitle: { fontSize: 24, fontWeight: '700', color: colors.textPrimary },
  card: {
    backgroundColor: colors.bgCard,
    borderWidth: 1,
    borderColor: colors.borderCard,
    borderRadius: 14,
    padding: 16,
    gap: 10,
  },
  cardTitle: { fontSize: 14, fontWeight: '500', color: colors.textPrimary },
  row: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 12 },
  rowValue: { flexShrink: 1, textAlign: 'right', fontSize: 14, color: colors.textPrimary },
  mono: { fontFamily: monoFont },
  num: { fontFamily: monoFont, color: colors.textPrimary, fontVariant: ['tabular-nums'] },
  hint: { fontSize: 13, lineHeight: 19, color: colors.textSecondary },
  error: { fontSize: 13, color: colors.danger },
  chip: { alignSelf: 'flex-start', paddingHorizontal: 8, paddingVertical: 3, borderRadius: 6 },
  chipText: { fontSize: 12, fontWeight: '500' },
  button: {
    minHeight: 48,
    borderRadius: 10,
    paddingHorizontal: 16,
    alignItems: 'center',
    justifyContent: 'center',
  },
  buttonDisabled: { backgroundColor: colors.primaryDisabled },
  buttonText: { fontSize: 15, fontWeight: '500' },
  demoBox: {
    gap: 8,
    padding: 10,
    borderRadius: 10,
    borderWidth: 1,
    borderStyle: 'dashed',
    borderColor: colors.demoBorder,
    backgroundColor: colors.demoSoft,
  },
  demoText: { fontSize: 12, color: colors.demo, fontWeight: '500' },
  segmented: { flexDirection: 'row', gap: 4, padding: 4, borderRadius: 10, backgroundColor: colors.bgMuted },
  segment: { flex: 1, minHeight: 40, borderRadius: 8, alignItems: 'center', justifyContent: 'center' },
  segmentOn: { backgroundColor: colors.bgCard },
  segmentText: { fontSize: 14, color: colors.textStrong },
  segmentTextOn: { color: colors.textPrimary, fontWeight: '500' },
  field: { gap: 6 },
  label: { fontSize: 13, color: colors.textStrong },
  inputRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    minHeight: 48,
    borderWidth: 1,
    borderColor: colors.borderInput,
    borderRadius: 10,
    paddingHorizontal: 12,
    backgroundColor: colors.bgCard,
  },
  inputInvalid: { borderColor: colors.danger },
  input: { flex: 1, fontSize: 16, color: colors.textPrimary, paddingVertical: 10 },
  loading: { marginVertical: 40 },
});

const buttonStyles = StyleSheet.create({
  primary: { backgroundColor: colors.primary },
  outline: { borderWidth: 1, borderColor: colors.borderInput, backgroundColor: colors.bgCard },
  danger: { borderWidth: 1, borderColor: colors.danger, backgroundColor: colors.bgCard },
  demo: { borderWidth: 1, borderColor: colors.demoBorder, backgroundColor: colors.bgCard },
  text: {},
});

const buttonTextStyles = StyleSheet.create({
  primary: { color: colors.bgCard },
  outline: { color: colors.textPrimary },
  danger: { color: colors.danger },
  demo: { color: colors.demo },
  text: { color: colors.primary },
});
