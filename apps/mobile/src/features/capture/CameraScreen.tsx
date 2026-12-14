import { CameraView, useCameraPermissions } from "expo-camera";
import { useLocalSearchParams, useRouter } from "expo-router";
import { Check, X } from "lucide-react-native";
import { useRef, useState } from "react";
import { Image, Pressable, ScrollView, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import type { PickedFile } from "../../lib/files";
import { haptic } from "../../lib/haptics";
import { Button } from "../../ui/core";
import { captureHandoff } from "./handoff";

/**
 * Native multi-shot receipt camera (expo-camera): snap every segment of a long
 * receipt, then Done hands the pages to Capture, which scans them right away.
 */
export default function CameraScreen() {
  const { wid = "" } = useLocalSearchParams<{ wid: string }>();
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const camera = useRef<CameraView>(null);
  const [permission, requestPermission] = useCameraPermissions();
  const [shots, setShots] = useState<PickedFile[]>([]);
  const [ready, setReady] = useState(false);
  const [busy, setBusy] = useState(false);

  const done = () => {
    if (shots.length > 0) {
      captureHandoff.addShots(shots);
      router.dismissTo(`/w/${wid}/capture?autoscan=1`);
    } else router.back();
  };

  const snap = async () => {
    if (!camera.current || busy) return;
    setBusy(true);
    try {
      const p = await camera.current.takePictureAsync({ quality: 0.85, exif: false });
      haptic.impact();
      setShots((s) => [...s, { uri: p.uri, name: `receipt-${s.length + 1}.jpg`, type: "image/jpeg", width: p.width, height: p.height }]);
    } finally {
      setBusy(false);
    }
  };

  if (!permission) return <View className="flex-1 bg-black" />;
  if (!permission.granted)
    return (
      <View className="flex-1 items-center justify-center bg-black px-8">
        <Text className="text-center text-[17px] font-semibold text-white">Camera access</Text>
        <Text className="mt-2 text-center text-[14px] text-white/70">Folio uses the camera only to photograph receipts.</Text>
        <Button className="mt-6" variant="positive" title="Allow camera" onPress={() => void requestPermission()} />
        <Button className="mt-2" variant="ghost" title="Not now" onPress={() => router.back()} />
      </View>
    );

  return (
    <View className="flex-1 bg-black">
      <CameraView ref={camera} style={{ flex: 1 }} facing="back" onCameraReady={() => setReady(true)} />
      <View className="absolute inset-x-0 top-0 flex-row items-center justify-between px-4" style={{ paddingTop: insets.top + 8 }}>
        <Pressable accessibilityRole="button" accessibilityLabel="Close camera" onPress={() => router.back()} className="h-10 w-10 items-center justify-center rounded-full bg-black/50">
          <X size={22} color="#fff" />
        </Pressable>
        <Text className="rounded-full bg-black/50 px-3 py-1 text-[13px] text-white">{shots.length === 0 ? "Fit the receipt in the frame" : `${shots.length} page${shots.length === 1 ? "" : "s"}`}</Text>
        <View className="w-10" />
      </View>
      <View className="absolute inset-x-0 bottom-0 bg-black/60 pt-3" style={{ paddingBottom: insets.bottom + 12 }}>
        {shots.length > 0 ? (
          <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 8, paddingHorizontal: 16 }}>
            {shots.map((s, i) => (
              <Image key={s.uri} source={{ uri: s.uri }} style={{ width: 44, height: 60, borderRadius: 6 }} accessibilityLabel={`Page ${i + 1}`} />
            ))}
          </ScrollView>
        ) : null}
        <View className="mt-3 flex-row items-center justify-between px-8">
          <View className="w-20" />
          <Pressable accessibilityRole="button" accessibilityLabel="Take photo" disabled={!ready || busy} onPress={() => void snap()} className="h-[72px] w-[72px] items-center justify-center rounded-full border-4 border-white">
            <View className="h-14 w-14 rounded-full bg-white" style={{ opacity: !ready || busy ? 0.5 : 1 }} />
          </Pressable>
          <Pressable accessibilityRole="button" accessibilityLabel={`Done, ${shots.length} pages`} onPress={done} className="h-11 w-20 flex-row items-center justify-center rounded-full bg-positive" style={{ opacity: shots.length ? 1 : 0.4 }}>
            <Check size={16} color="#000" />
            <Text className="ml-1 font-semibold text-black">Done</Text>
          </Pressable>
        </View>
      </View>
    </View>
  );
}
