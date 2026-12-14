import type { CategoryIconKey } from "@folio/shared/tokens";
import {
  Apple, Baby, Banknote, Bike, BookOpen, Briefcase, Bus, Car, Coffee, Droplets, Dumbbell, Film, Fuel, Gamepad2, Gift, GraduationCap, HeartPulse,
  Home, Landmark, Laptop, Lightbulb, type LucideIcon, Music, PawPrint, Pill, Plane, Receipt, Scissors, Shapes, Shield, Shirt, ShoppingBag,
  ShoppingCart, Smartphone, Sparkles, Tag, Ticket, TrainFront, Tv, Utensils, Wallet, WashingMachine, Wifi, Wine, Wrench, Zap,
} from "lucide-react-native";

/** Same curated keys as apps/web (typed against @folio/shared/tokens). */
export const CATEGORY_ICONS: Record<CategoryIconKey, LucideIcon> = {
  home: Home, cart: ShoppingCart, bag: ShoppingBag, utensils: Utensils, coffee: Coffee, apple: Apple, wine: Wine, car: Car, fuel: Fuel, bus: Bus,
  train: TrainFront, bike: Bike, plane: Plane, health: HeartPulse, pill: Pill, fitness: Dumbbell, shirt: Shirt, gift: Gift, film: Film, music: Music,
  game: Gamepad2, tv: Tv, ticket: Ticket, book: BookOpen, education: GraduationCap, work: Briefcase, laptop: Laptop, phone: Smartphone, wifi: Wifi,
  power: Zap, light: Lightbulb, water: Droplets, laundry: WashingMachine, tools: Wrench, pet: PawPrint, baby: Baby, beauty: Scissors, sparkles: Sparkles,
  insurance: Shield, bank: Landmark, cash: Banknote, wallet: Wallet, tag: Tag, receipt: Receipt, other: Shapes,
};

export function CategoryIcon({ name, size = 16, color }: { name: string | null | undefined; size?: number; color: string }) {
  const Icon = (name && CATEGORY_ICONS[name as CategoryIconKey]) || Shapes;
  return <Icon size={size} color={color} />;
}
