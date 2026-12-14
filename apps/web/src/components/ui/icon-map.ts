import {
  Baby, Banknote, Bike, BookOpen, Briefcase, Bus, Car, Coffee, Dumbbell, Film, Fuel, Gamepad2, Gift, GraduationCap, HeartPulse, Home, Landmark,
  Laptop, Lightbulb, type LucideIcon, Music, PawPrint, Pill, Plane, Receipt, Shirt, ShoppingBag, ShoppingCart, Smartphone, Sparkles, Shapes,
  TrainFront, Utensils, Wifi, Wine, Wrench, Zap, Apple, Droplets, Scissors, Shield, Tag, Ticket, Tv, WashingMachine, Wallet,
} from "lucide-react";
import type { CategoryIconKey } from "@folio/shared/tokens";

/**
 * Curated icon set for categories (never the full lucide map: it would pull
 * ~1,500 icons into the bundle). Keys are stored in categories.icon.
 */
export const CATEGORY_ICONS: Record<CategoryIconKey, LucideIcon> = {
  home: Home, cart: ShoppingCart, bag: ShoppingBag, utensils: Utensils, coffee: Coffee, apple: Apple, wine: Wine, car: Car, fuel: Fuel, bus: Bus,
  train: TrainFront, bike: Bike, plane: Plane, health: HeartPulse, pill: Pill, fitness: Dumbbell, shirt: Shirt, gift: Gift, film: Film, music: Music,
  game: Gamepad2, tv: Tv, ticket: Ticket, book: BookOpen, education: GraduationCap, work: Briefcase, laptop: Laptop, phone: Smartphone, wifi: Wifi,
  power: Zap, light: Lightbulb, water: Droplets, laundry: WashingMachine, tools: Wrench, pet: PawPrint, baby: Baby, beauty: Scissors, sparkles: Sparkles,
  insurance: Shield, bank: Landmark, cash: Banknote, wallet: Wallet, tag: Tag, receipt: Receipt, other: Shapes,
};

export { CATEGORY_ICON_KEYS } from "@folio/shared/tokens";
