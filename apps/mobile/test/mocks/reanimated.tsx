// Minimal Reanimated 4 test double covering exactly the API surface Folio uses
// (Animated.View, shared values, animated styles, springs, layout animations).
import { View } from "react-native";

type Builder = { springify: () => Builder; stiffness: (n: number) => Builder; damping: (n: number) => Builder; duration: (n: number) => Builder };
const builder = (): Builder => {
  const b: Builder = { springify: () => b, stiffness: () => b, damping: () => b, duration: () => b };
  return b;
};

export const useSharedValue = <T,>(v: T) => ({ value: v });
export const useAnimatedStyle = (fn: () => object) => fn();
export const withSpring = <T,>(v: T) => v;
export const withTiming = <T,>(v: T) => v;
export const interpolate = (x: number, input: number[], output: number[]) => {
  const [i0, i1] = input as [number, number];
  const [o0, o1] = output as [number, number];
  const t = Math.max(0, Math.min(1, (x - i0) / (i1 - i0 || 1)));
  return o0 + t * (o1 - o0);
};
export const runOnJS = <A extends unknown[]>(fn: (...a: A) => void) => fn;
export const FadeInDown = builder();
export const FadeOutDown = builder();
export const LinearTransition = builder();

export const createAnimatedComponent = <C,>(c: C) => c;
export const useEvent = () => () => {};
export const useHandler = () => ({ context: {}, doDependenciesDiffer: false, useWeb: false });
export const makeMutable = <T,>(v: T) => ({ value: v });
export const isSharedValue = (v: unknown) => !!v && typeof v === "object" && "value" in (v as object);
export const useAnimatedProps = (fn: () => object) => fn();
export const useAnimatedReaction = () => {};
export const useDerivedValue = <T,>(fn: () => T) => ({ value: fn() });
export const cancelAnimation = () => {};

const Animated = { View, createAnimatedComponent };
export default Animated;
