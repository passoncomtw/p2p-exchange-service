// 設計稿的向量圖示（24 x 24）
import * as React from 'react';
import Svg, { Circle, Path, Rect } from 'react-native-svg';

export interface IconProps {
  color: string;
  size?: number;
}

function Icon({
  size = 22,
  color,
  strokeWidth = 2,
  children,
}: IconProps & { strokeWidth?: number; children: React.ReactNode }) {
  return (
    <Svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke={color}
      strokeWidth={strokeWidth}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {children}
    </Svg>
  );
}

export const BackIcon = (props: IconProps) => (
  <Icon {...props}>
    <Path d="M15 18l-6-6 6-6" />
  </Icon>
);

export const ChevronDownIcon = (props: IconProps) => (
  <Icon {...props}>
    <Path d="M6 9l6 6 6-6" />
  </Icon>
);

export const CloseIcon = ({ strokeWidth, ...props }: IconProps & { strokeWidth?: number }) => (
  <Icon {...props} strokeWidth={strokeWidth}>
    <Path d="M6 6l12 12M18 6L6 18" />
  </Icon>
);

export const CheckIcon = (props: IconProps) => (
  <Icon {...props} strokeWidth={2.5}>
    <Path d="M5 12l5 5L20 7" />
  </Icon>
);

export const LockIcon = (props: IconProps) => (
  <Icon {...props}>
    <Rect x={5} y={11} width={14} height={10} rx={2} />
    <Path d="M8 11V7a4 4 0 0 1 8 0v4" />
  </Icon>
);

export const CopyIcon = (props: IconProps) => (
  <Icon {...props}>
    <Rect x={9} y={9} width={11} height={11} rx={2} />
    <Path d="M5 15V5a2 2 0 0 1 2-2h10" />
  </Icon>
);

export const MarketIcon = (props: IconProps) => (
  <Icon {...props} strokeWidth={1.8}>
    <Path d="M3 9l1.5-5h15L21 9" />
    <Path d="M3 9h18v2a3 3 0 0 1-6 0 3 3 0 0 1-6 0 3 3 0 0 1-6 0z" />
    <Path d="M5 13v7h14v-7" />
  </Icon>
);

export const OrdersIcon = (props: IconProps) => (
  <Icon {...props} strokeWidth={1.8}>
    <Rect x={5} y={3} width={14} height={18} rx={2} />
    <Path d="M9 8h6M9 12h6M9 16h4" />
  </Icon>
);

export const WalletIcon = (props: IconProps) => (
  <Icon {...props} strokeWidth={1.8}>
    <Rect x={3} y={6} width={18} height={14} rx={2} />
    <Path d="M3 10h18" />
    <Path d="M16 15h2" />
  </Icon>
);

export const ProfileIcon = (props: IconProps) => (
  <Icon {...props} strokeWidth={1.8}>
    <Circle cx={12} cy={8} r={4} />
    <Path d="M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6" />
  </Icon>
);
