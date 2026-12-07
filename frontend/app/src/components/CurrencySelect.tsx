import * as React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { IconSymbol } from '@/components/ui/IconSymbol';
import { colors } from '@/theme';

const DISABLED_CURRENCIES = ['ETH', 'TWD', 'HKD'];

/** 幣別下拉選單：本版只開放 USDT */
export default function CurrencySelect() {
  const [open, setOpen] = React.useState(false);
  return (
    <View style={styles.wrap}>
      <TouchableOpacity
        style={styles.select}
        onPress={() => setOpen((v) => !v)}
        accessibilityRole="button"
        accessibilityLabel="幣別"
        accessibilityState={{ expanded: open }}
      >
        <Text style={styles.text}>USDT</Text>
        <IconSymbol name={open ? 'chevron-up' : 'chevron-down'} size={16} color={colors.textStrong} />
      </TouchableOpacity>
      {open ? (
        <View style={styles.menu}>
          <TouchableOpacity style={styles.option} onPress={() => setOpen(false)} accessibilityRole="menuitem">
            <Text style={styles.text}>USDT</Text>
          </TouchableOpacity>
          {DISABLED_CURRENCIES.map((currency) => (
            <View key={currency} style={styles.option} accessibilityState={{ disabled: true }}>
              <Text style={styles.disabled}>{currency}（未開放）</Text>
            </View>
          ))}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { alignSelf: 'flex-end', minWidth: 140, gap: 4 },
  select: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    minHeight: 40,
    paddingHorizontal: 12,
    borderRadius: 10,
    borderWidth: 1,
    borderColor: colors.borderInput,
    backgroundColor: colors.bgCard,
  },
  menu: { borderRadius: 10, borderWidth: 1, borderColor: colors.borderCard, backgroundColor: colors.bgCard },
  option: { minHeight: 40, justifyContent: 'center', paddingHorizontal: 12 },
  text: { fontSize: 14, color: colors.textPrimary },
  disabled: { fontSize: 14, color: colors.textPlaceholder },
});
