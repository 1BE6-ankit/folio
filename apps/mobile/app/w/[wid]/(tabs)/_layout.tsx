import { Tabs } from "expo-router";
import { BarChart3, FolderTree, Home, Plus, ScrollText } from "lucide-react-native";
import { Text, View } from "react-native";

import { useTheme } from "../../../../src/lib/theme";

export default function TabsLayout() {
  const { colors } = useTheme();
  const label = (t: string) => ({ focused }: { focused: boolean }) => <Text style={{ fontSize: 11, fontWeight: "500", color: focused ? colors.textPrimary : colors.textTertiary }}>{t}</Text>;
  return (
    <Tabs
      screenOptions={{
        headerShown: false,
        tabBarStyle: { backgroundColor: colors.background, borderTopColor: colors.hairline, height: 88, paddingTop: 6 },
        tabBarActiveTintColor: colors.textPrimary,
        tabBarInactiveTintColor: colors.textTertiary,
      }}
    >
      <Tabs.Screen name="index" options={{ title: "Home", tabBarLabel: label("Home"), tabBarIcon: ({ color }) => <Home size={22} color={color} /> }} />
      <Tabs.Screen name="ledger" options={{ title: "Ledger", tabBarLabel: label("Ledger"), tabBarIcon: ({ color }) => <ScrollText size={22} color={color} /> }} />
      <Tabs.Screen
        name="capture"
        options={{
          title: "Capture",
          tabBarAccessibilityLabel: "Capture",
          tabBarLabel: () => null,
          tabBarIcon: () => (
            <View className="mt-3 h-12 w-12 items-center justify-center rounded-full" style={{ backgroundColor: colors.positive }}>
              <Plus size={26} color="#000" />
            </View>
          ),
        }}
      />
      <Tabs.Screen name="analytics" options={{ title: "Insights", tabBarLabel: label("Insights"), tabBarIcon: ({ color }) => <BarChart3 size={22} color={color} /> }} />
      <Tabs.Screen name="manage" options={{ title: "Manage", tabBarLabel: label("Manage"), tabBarIcon: ({ color }) => <FolderTree size={22} color={color} /> }} />
    </Tabs>
  );
}
