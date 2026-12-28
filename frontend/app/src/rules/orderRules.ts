import { isKycApproved } from '@/constants/kyc';
import type { SystemSettings } from '@/apis/systemSettingsApi';
import type { KycStatus } from '@/interfaces/kyc';
import type { MarketListingItem } from '@/interfaces/listing';
import type { OrderUsage } from '@/interfaces/order';
import { compare, formatTwd, maxOrderTwd, minOrderTwd } from '@/utils/decimal';

export interface OrderConditions {
  listing: MarketListingItem;
  settings: SystemSettings;
  kycStatus: KycStatus;
  usage: OrderUsage;
  /** 使用者出售 USDT 時另受可用餘額限制 */
  userSells: boolean;
  available: string;
}

/** 可下單範圍（新台幣整數元）；後端同時檢查掛單與平台單筆限額，取兩者較嚴者 */
export function getOrderLimits({ listing, settings, userSells, available }: OrderConditions) {
  const minFiat = compare(listing.minOrderFiat, settings.orderMinFiat) >= 0 ? listing.minOrderFiat : settings.orderMinFiat;
  const maxFiat = compare(listing.maxOrderFiat, settings.orderMaxFiat) <= 0 ? listing.maxOrderFiat : settings.orderMaxFiat;
  const listingMax = maxOrderTwd(listing.remainingAmount, listing.price, maxFiat);
  const walletMax = userSells ? maxOrderTwd(available, listing.price, maxFiat) : listingMax;
  return { min: minOrderTwd(minFiat), max: Math.min(listingMax, walletMax), listingMax };
}

/** 回傳不能下單的原因；空字串代表沒有問題（尚未輸入金額也不算錯誤） */
export function validateOrder(conditions: OrderConditions, amount: string): string {
  const { listing, settings, kycStatus, usage, userSells } = conditions;
  const { min, max, listingMax } = getOrderLimits(conditions);

  if (!isKycApproved(kycStatus)) return '完成實名檢查後才能下單';
  if (listing.status !== 'active') return '此掛單已無法下單';
  if (usage.activeOrders >= settings.maxActiveOrders) return '你有一筆進行中的訂單，完成或取消後才能再下單';
  if (usage.cancelledToday >= settings.maxDailyCancellations) {
    return `今日已取消 ${settings.maxDailyCancellations} 次，暫停下單至明日`;
  }
  if (userSells && max < min) return `可用 USDT 不足，未達此掛單單筆最低限額 NT$ ${formatTwd(min)}`;
  if (amount === '') return '';
  if (!/^\d+$/.test(amount) || Number(amount) <= 0) return '請輸入整數金額（新台幣元）';
  if (Number(amount) < min) return `低於單筆最低限額 NT$ ${formatTwd(min)}`;
  if (Number(amount) > max) {
    return max < listingMax
      ? `可用 USDT 不足，最多可出售 NT$ ${formatTwd(max)}`
      : `超過可下單上限 NT$ ${formatTwd(max)}（受掛單剩餘數量限制）`;
  }
  return '';
}
