import { Text, View } from "react-native";
import Svg, { Path, Rect } from "react-native-svg";

import { useTheme } from "../lib/theme";

export function Logo() {
  const { colors } = useTheme();
  return (
    <View className="flex-row items-center" accessibilityLabel="Folio">
      <Svg width={26} height={26} viewBox="0 0 32 32">
        <Rect width={32} height={32} rx={8} fill={colors.textPrimary} />
        <Rect x={8} y={7} width={3} height={18} rx={1.5} fill="#10B981" />
        <Path d="M14 9h10M14 16h7M14 23h9" stroke={colors.background} strokeWidth={2.4} strokeLinecap="round" />
      </Svg>
      <Text className="ml-2 text-[18px] font-semibold tracking-tight text-fg">Folio</Text>
    </View>
  );
}
