import { dateLabel } from "@folio/shared/features";
import { formatMinor } from "@folio/shared/math";
import type { Bill } from "@folio/shared/schemas";
import { useRouter } from "expo-router";
import { Paperclip, Repeat } from "lucide-react-native";
import { Pressable, Text, View } from "react-native";

import { useTheme } from "../lib/theme";
import { useLookups, useWorkspace } from "../lib/workspace";
import { Tag } from "../ui/core";
import { Money } from "../ui/Money";

/** A bill in a feed: umbrella rail, merchant, date, amount, reconcile dot. */
export function BillRow({ bill }: { bill: Bill }) {
  const { wid, locale } = useWorkspace();
  const { categoryById } = useLookups();
  const { colors } = useTheme();
  const router = useRouter();
  const cat = categoryById.get(bill.overview_category_id ?? bill.items[0]?.category_id ?? "");
  const title = bill.overview_display_name || bill.merchant_name;
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={`${title}, ${formatMinor(bill.effective_base_amount_minor, bill.base_currency, { locale })}`} onPress={() => router.push(`/w/${wid}/bills/${bill.id}`)} className="flex-row items-center py-3 pl-4 pr-3" style={({ pressed }) => (pressed ? { backgroundColor: colors.surface } : undefined)}>
      <View className="absolute bottom-2.5 left-0 top-2.5 w-[3px] rounded-full" style={{ backgroundColor: cat?.effective_color ?? colors.textTertiary }} />
      <View className="flex-1 pr-3">
        <View className="flex-row items-center gap-2">
          <Text className="flex-shrink text-[15px] font-medium text-fg" numberOfLines={1}>
            {title}
          </Text>
          {bill.status === "draft" ? <Tag label="Draft" /> : null}
          {bill.status === "pending_recurring" ? <Tag label="Pending" color="#F59E0B" /> : null}
          {bill.recurring_template_id && bill.status === "confirmed" ? <Repeat size={13} color={colors.textTertiary} /> : null}
          {bill.attachments.length > 0 ? <Paperclip size={13} color={colors.textTertiary} /> : null}
        </View>
        <Text className="mt-0.5 text-[13px] text-muted" numberOfLines={1}>
          {dateLabel(bill.transaction_date, locale)}
          {cat ? ` · ${cat.name}` : ""}
          {bill.item_count > 0 ? ` · ${bill.item_count} item${bill.item_count === 1 ? "" : "s"}` : ""}
        </Text>
      </View>
      <View className="items-end">
        <Money minor={bill.effective_base_amount_minor} currency={bill.base_currency} />
        {bill.currency_code !== bill.base_currency ? <Money minor={bill.effective_amount_minor} currency={bill.currency_code} size="xs" tone="muted" /> : null}
      </View>
      <View accessibilityLabel={bill.is_reconciled ? "Reconciled" : "Not reconciled"} className="ml-3 h-2 w-2 rounded-full border" style={bill.is_reconciled ? { backgroundColor: colors.positive, borderColor: colors.positive } : { borderColor: colors.textTertiary }} />
    </Pressable>
  );
}
