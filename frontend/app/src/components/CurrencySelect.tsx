import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { ChevronDownIcon } from '@/components/icons';
import { colors, fonts, fontSize, radius, spacing, textStyles } from '@/theme';

const DISABLED_CURRENCIES = ['ETH', 'TWD', 'HKD'];

/** 幣別下拉選單：本版只開放 USDT。left 為同列左側的標題 */
export default function CurrencySelect({ left, style }: { left?: React.ReactNode; style?: object }) {
  const [open, setOpen] = React.useState(false);
  return (
    <View style={[styles.wrap, style]}>
      <View style={styles.row}>
        {left ?? <Text style={textStyles.label}>幣別</Text>}
        <TouchableOpacity
          style={styles.select}
          onPress={() => setOpen((v) => !v)}
          accessibilityRole="button"
          accessibilityLabel="幣別"
          accessibilityState={{ expanded: open }}
        >
          <Text style={styles.text}>USDT</Text>
          <ChevronDownIcon size={16} color={colors.textPrimary} />
        </TouchableOpacity>
      </View>
      {open ? (
        <View style={styles.menu}>
          <TouchableOpacity style={styles.option} onPress={() => setOpen(false)} accessibilityRole="menuitem">
            <Text style={styles.text}>USDT</Text>
          </TouchableOpacity>
          {DISABLED_CURRENCIES.map((currency) => (
            <View key={currency} style={styles.option} accessibilityState={{ disabled: true }}>
              <Text style={[styles.text, styles.disabled]}>{currency}（未開放）</Text>
            </View>
          ))}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: spacing.xs },
  row: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: spacing.lg },
  select: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    width: 140,
    height: 40,
    paddingHorizontal: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.borderInput,
    backgroundColor: colors.bgCard,
  },
  menu: {
    alignSelf: 'flex-end',
    minWidth: 140,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.borderCard,
    backgroundColor: colors.bgCard,
  },
  option: { minHeight: 40, justifyContent: 'center', paddingHorizontal: spacing.lg },
  text: { fontFamily: fonts.regular, fontSize: fontSize.md, color: colors.textPrimary },
  disabled: { color: colors.textPlaceholder },
});
