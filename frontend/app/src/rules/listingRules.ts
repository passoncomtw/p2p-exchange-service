import type { MarketListingItem } from '@/interfaces/listing';
import { maxOrderTwd, minOrderTwd } from '@/utils/decimal';

/** 排除自己的掛單，以及剩餘數量換算後低於單筆下限而無法下單的掛單 */
export const filterOrderableListings = (listings: MarketListingItem[], userId: number | undefined) =>
  listings.filter(
    (listing) =>
      listing.userId !== userId &&
      maxOrderTwd(listing.remainingAmount, listing.price, listing.maxOrderFiat) >= minOrderTwd(listing.minOrderFiat),
  );
