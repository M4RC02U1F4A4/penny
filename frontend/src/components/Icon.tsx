// The icons accounts and categories can carry: a fixed set, so the bundle
// holds only these. Any other name falls back to a tag.
import {
  Baby, Banknote, Bike, BookOpen, Briefcase, Bus, Car, Coffee, Coins, CreditCard, Dog, Dumbbell, Film, Fuel,
  Gamepad2, Gift, GraduationCap, Heart, House, Landmark, Laptop, type LucideIcon, Music, Percent, Phone, PiggyBank, Pill,
  Plane, Receipt, Repeat, Settings, Shirt, ShoppingBag, ShoppingBasket, Tag, Ticket, TrainFront, TrendingUp,
  Utensils, Vault, Wallet, Wrench, Zap,
} from 'lucide-react'

export const ICONS: Record<string, LucideIcon> = {
  landmark: Landmark, 'credit-card': CreditCard, banknote: Banknote, wallet: Wallet, 'piggy-bank': PiggyBank,
  vault: Vault, 'trending-up': TrendingUp, utensils: Utensils, 'shopping-basket': ShoppingBasket,
  'shopping-bag': ShoppingBag, fuel: Fuel, car: Car, 'train-front': TrainFront, bus: Bus, bike: Bike, plane: Plane,
  gift: Gift, heart: Heart, pill: Pill, briefcase: Briefcase, ticket: Ticket, 'gamepad-2': Gamepad2, laptop: Laptop,
  house: House, shirt: Shirt, repeat: Repeat, receipt: Receipt, settings: Settings, tag: Tag, coins: Coins,
  'book-open': BookOpen, music: Music, dumbbell: Dumbbell, baby: Baby, dog: Dog, 'graduation-cap': GraduationCap,
  wrench: Wrench, zap: Zap, phone: Phone, film: Film, coffee: Coffee, percent: Percent,
}

export const CATEGORY_ICONS = [
  'utensils', 'shopping-basket', 'house', 'car', 'train-front', 'gift', 'heart', 'plane', 'shirt', 'repeat', 'fuel',
  'pill', 'briefcase', 'ticket', 'laptop', 'coffee', 'film', 'music', 'dumbbell', 'book-open', 'graduation-cap',
  'baby', 'dog', 'wrench', 'zap', 'phone', 'coins', 'percent', 'tag',
]

export const COLORS = [
  '#ea9a3e', '#4da568', '#6ad28a', '#61c9ea', '#6471eb', '#8b5cf6', '#c75ce0', '#e0518f', '#db5a54', '#ec5a2a',
  '#f2c94c', '#a3c95a', '#2bb3a3', '#3b82f6', '#1e40af', '#a78bfa', '#f472b6', '#b07d55', '#7c8a99', '#0f766e',
]

export function Icon({ name, size }: { name: string; size?: number }) {
  // Only the set's own names: a name like `constructor` or `toString`
  // would find the object's own members instead (issue #217).
  const C = (Object.hasOwn(ICONS, name) && ICONS[name]) || Tag
  return <C size={size} aria-hidden />
}
