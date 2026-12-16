import { ActivityIndicator, Switch, View } from "react-native";
import { useTranslation } from "react-i18next";
import { ThemedText } from "@/components/themed-text";
import { ModalCard } from "@/components/common/ModalCard";
import { RowTextButton } from "@/components/common/RowTextButton";
import type { PluginDeliveryDto, PluginDto } from "@/api/plugins";
import { styles } from "./PluginsCard.styles";

function smsDeliveryStatus(reason?: string | null) {
  if (reason?.startsWith("skipped_")) return "skipped";
  switch (reason) {
    case "gateway_pending":
    case "gateway_processed":
      return "accepted";
    case "gateway_sent":
      return "sent";
    case "gateway_delivered":
      return "delivered";
    case "gateway_failed":
      return "failed";
  }
}

export function PluginDeliveriesModal({
  plugin,
  deliveries,
  loading,
  problemsOnly,
  busy,
  borderColor,
  mutedColor,
  primaryColor,
  onToggleProblemsOnly,
  onSelectReplay,
  onDismiss,
}: {
  plugin: PluginDto | null;
  deliveries: PluginDeliveryDto[];
  loading: boolean;
  problemsOnly: boolean;
  busy: boolean;
  borderColor: string;
  mutedColor: string;
  primaryColor: string;
  onToggleProblemsOnly: (next: boolean) => void;
  onSelectReplay: (plugin: PluginDto, deliveryRef: string) => void;
  onDismiss: () => void;
}) {
  const { t } = useTranslation();

  const isSms = plugin?.manifestId === "smsgate";

  return (
    <ModalCard
      visible={plugin !== null}
      title={t("admin.settings.plugins.deliveriesModalTitle", {
        name: plugin?.name ?? "",
      })}
      onDismiss={onDismiss}
      dismissLabel={t("common.actions.close")}
    >
      <View style={styles.filterRow}>
        <ThemedText style={{ fontSize: 13 }}>
          {t("admin.settings.plugins.problemsOnlyLabel")}
        </ThemedText>
        <Switch value={problemsOnly} onValueChange={onToggleProblemsOnly} />
      </View>

      {loading ? (
        <ActivityIndicator color={primaryColor} />
      ) : deliveries.length === 0 ? (
        <ThemedText style={{ color: mutedColor, fontSize: 13 }}>
          {t("admin.settings.plugins.noDeliveries")}
        </ThemedText>
      ) : (
        <View style={styles.deliveryList}>
          {deliveries.map((item) => {
            const status = isSms ? smsDeliveryStatus(item.reason) : undefined;
            return (
              <View key={item.deliveryRef} style={[styles.deliveryRow, { borderColor }]}>
                <View style={styles.deliveryInfo}>
                  <ThemedText style={styles.deliveryTitle}>
                    {item.eventType}
                    {item.targetRef ? ` · ${item.targetRef}` : ""}
                  </ThemedText>
                  <ThemedText style={[styles.deliverySub, { color: mutedColor }]}>
                    {status ? t(`admin.settings.plugins.smsDeliveryStatus.${status}`) : item.status}{" "}
                    · {t("admin.settings.plugins.attempts", { count: item.attempts })}
                    {item.reason ? ` · ${item.reason}` : ""}
                  </ThemedText>
                </View>
                {item.canReplay && plugin && !isSms && (
                  <RowTextButton
                    label={t("admin.settings.plugins.replayButton")}
                    color={primaryColor}
                    onPress={() => onSelectReplay(plugin, item.deliveryRef)}
                    disabled={busy}
                  />
                )}
              </View>
            );
          })}
        </View>
      )}
    </ModalCard>
  );
}
