import { StackActions } from '@react-navigation/native';
import { navigationRef } from './navigationRef';

/** 等待回應期間使用者可能已離開；只有仍停留在送出操作的畫面時才導頁 */
function isShowing(name: string, id?: number): boolean {
  if (!navigationRef.isReady()) return false;
  const route = navigationRef.getCurrentRoute();
  const params = route?.params as { id?: number } | undefined;
  return route?.name === name && (id === undefined || params?.id === id);
}

export function openCreatedOrder(listingId: number, orderId: number): void {
  if (isShowing('ListingDetail', listingId)) {
    navigationRef.dispatch(StackActions.replace('OrderDetail', { id: orderId }));
  }
}

export function openCreatedFiatDeposit(id: number): void {
  if (isShowing('CryptoDeposit')) navigationRef.navigate('FiatDeposit', { id });
}

export function leaveCryptoWithdraw(): void {
  if (isShowing('CryptoWithdraw')) navigationRef.goBack();
}

export function leaveFiatDeposit(id: number): void {
  if (isShowing('FiatDeposit', id)) {
    navigationRef.dispatch(StackActions.popTo('Tabs', { screen: 'Wallet' }));
  }
}
