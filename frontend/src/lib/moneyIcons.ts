import {
  Activity,
  Anchor,
  Apple,
  Archive,
  Baby,
  BadgeDollarSign,
  Banknote,
  Bed,
  Bell,
  Beer,
  Bike,
  BookOpen,
  Boxes,
  Briefcase,
  Brush,
  Bus,
  Cake,
  Calculator,
  Calendar,
  Camera,
  Car,
  ChartPie,
  CircleDollarSign,
  Clapperboard,
  Clock,
  Cloud,
  Code,
  Coffee,
  Coins,
  Compass,
  CreditCard,
  Crown,
  CupSoda,
  Droplet,
  Dumbbell,
  Film,
  Flame,
  Flower2,
  Folder,
  Fuel,
  Gamepad2,
  Gem,
  Gift,
  GraduationCap,
  HandCoins,
  HandHeart,
  Heart,
  HeartPulse,
  House,
  KeyRound,
  Lamp,
  Landmark,
  Laptop,
  Leaf,
  Library,
  Lightbulb,
  Luggage,
  Map as MapIcon,
  Medal,
  Moon,
  Music,
  Package,
  Palette,
  PawPrint,
  PenTool,
  Pill,
  PiggyBank,
  Plane,
  PlaneTakeoff,
  Plug,
  Popcorn,
  Receipt,
  Repeat,
  Rocket,
  Salad,
  Sandwich,
  Scale,
  Scissors,
  Shapes,
  Shield,
  Ship,
  Shirt,
  ShoppingBag,
  ShoppingCart,
  Smartphone,
  Sofa,
  Sparkles,
  Star,
  Stethoscope,
  Sun,
  Tag,
  Target,
  Ticket,
  Toolbox,
  Trash2,
  TrainFront,
  TrendingUp,
  Trophy,
  Tv,
  Users,
  Utensils,
  UtensilsCrossed,
  Wallet,
  Waves,
  Wifi,
  Wrench,
  Zap,
} from "lucide-svelte";
import type { IconComponent } from "./nav";

export interface CategoryIconOption {
  key: string;
  label: string;
  icon: IconComponent;
  group: string;
}

/** Curated, minimal category icon library. Keys are stored in finance_categories.icon. */
export const categoryIconOptions: CategoryIconOption[] = [
  // Food & drink
  { key: "utensils", label: "Food", icon: Utensils, group: "Food" },
  { key: "utensils-crossed", label: "Dining", icon: UtensilsCrossed, group: "Food" },
  { key: "coffee", label: "Coffee", icon: Coffee, group: "Food" },
  { key: "cup-soda", label: "Drinks", icon: CupSoda, group: "Food" },
  { key: "sandwich", label: "Lunch", icon: Sandwich, group: "Food" },
  { key: "salad", label: "Healthy", icon: Salad, group: "Food" },
  { key: "apple", label: "Fruit", icon: Apple, group: "Food" },
  { key: "cake", label: "Dessert", icon: Cake, group: "Food" },
  { key: "beer", label: "Bar", icon: Beer, group: "Food" },
  { key: "popcorn", label: "Snacks", icon: Popcorn, group: "Food" },
  // Shopping
  { key: "shopping-cart", label: "Groceries", icon: ShoppingCart, group: "Shopping" },
  { key: "shopping-bag", label: "Shopping", icon: ShoppingBag, group: "Shopping" },
  { key: "shirt", label: "Clothing", icon: Shirt, group: "Shopping" },
  { key: "smartphone", label: "Electronics", icon: Smartphone, group: "Shopping" },
  { key: "laptop", label: "Computer", icon: Laptop, group: "Shopping" },
  { key: "package", label: "Household", icon: Package, group: "Shopping" },
  { key: "boxes", label: "Supplies", icon: Boxes, group: "Shopping" },
  { key: "gift", label: "Gifts", icon: Gift, group: "Shopping" },
  { key: "scissors", label: "Personal care", icon: Scissors, group: "Shopping" },
  { key: "brush", label: "Beauty", icon: Brush, group: "Shopping" },
  // Home & bills
  { key: "house", label: "Housing", icon: House, group: "Home" },
  { key: "sofa", label: "Furniture", icon: Sofa, group: "Home" },
  { key: "lamp", label: "Home items", icon: Lamp, group: "Home" },
  { key: "zap", label: "Electricity", icon: Zap, group: "Home" },
  { key: "droplet", label: "Water", icon: Droplet, group: "Home" },
  { key: "wifi", label: "Internet", icon: Wifi, group: "Home" },
  { key: "plug", label: "Utilities", icon: Plug, group: "Home" },
  { key: "flame", label: "Gas", icon: Flame, group: "Home" },
  { key: "key-round", label: "Rent", icon: KeyRound, group: "Home" },
  { key: "wrench", label: "Repairs", icon: Wrench, group: "Home" },
  { key: "toolbox", label: "Maintenance", icon: Toolbox, group: "Home" },
  { key: "trash-2", label: "Waste", icon: Trash2, group: "Home" },
  // Transport & travel
  { key: "car", label: "Car", icon: Car, group: "Transport" },
  { key: "bus", label: "Transit", icon: Bus, group: "Transport" },
  { key: "train-front", label: "Train", icon: TrainFront, group: "Transport" },
  { key: "bike", label: "Bike", icon: Bike, group: "Transport" },
  { key: "fuel", label: "Fuel", icon: Fuel, group: "Transport" },
  { key: "plane", label: "Travel", icon: Plane, group: "Transport" },
  { key: "plane-takeoff", label: "Flights", icon: PlaneTakeoff, group: "Transport" },
  { key: "ship", label: "Cruise", icon: Ship, group: "Transport" },
  { key: "bed", label: "Hotel", icon: Bed, group: "Transport" },
  { key: "luggage", label: "Trip", icon: Luggage, group: "Transport" },
  { key: "map", label: "Local travel", icon: MapIcon, group: "Transport" },
  { key: "compass", label: "Adventure", icon: Compass, group: "Transport" },
  // Health & family
  { key: "heart-pulse", label: "Health", icon: HeartPulse, group: "Health" },
  { key: "stethoscope", label: "Doctor", icon: Stethoscope, group: "Health" },
  { key: "pill", label: "Medicine", icon: Pill, group: "Health" },
  { key: "dumbbell", label: "Fitness", icon: Dumbbell, group: "Health" },
  { key: "activity", label: "Wellness", icon: Activity, group: "Health" },
  { key: "baby", label: "Family", icon: Baby, group: "Health" },
  { key: "paw-print", label: "Pets", icon: PawPrint, group: "Health" },
  { key: "heart", label: "Care", icon: Heart, group: "Health" },
  { key: "hand-heart", label: "Donations", icon: HandHeart, group: "Health" },
  // Work, money & growth
  { key: "briefcase", label: "Business", icon: Briefcase, group: "Money" },
  { key: "banknote", label: "Salary", icon: Banknote, group: "Money" },
  { key: "wallet", label: "Wallet", icon: Wallet, group: "Money" },
  { key: "coins", label: "Cash", icon: Coins, group: "Money" },
  { key: "piggy-bank", label: "Savings", icon: PiggyBank, group: "Money" },
  { key: "credit-card", label: "Card", icon: CreditCard, group: "Money" },
  { key: "landmark", label: "Bank", icon: Landmark, group: "Money" },
  { key: "trending-up", label: "Investments", icon: TrendingUp, group: "Money" },
  { key: "chart-pie", label: "Portfolio", icon: ChartPie, group: "Money" },
  { key: "circle-dollar-sign", label: "Income", icon: CircleDollarSign, group: "Money" },
  { key: "badge-dollar-sign", label: "Freelance", icon: BadgeDollarSign, group: "Money" },
  { key: "hand-coins", label: "Allowance", icon: HandCoins, group: "Money" },
  { key: "repeat", label: "Subscriptions", icon: Repeat, group: "Money" },
  { key: "receipt", label: "Bills", icon: Receipt, group: "Money" },
  { key: "shield", label: "Insurance", icon: Shield, group: "Money" },
  { key: "calculator", label: "Taxes", icon: Calculator, group: "Money" },
  { key: "scale", label: "Legal", icon: Scale, group: "Money" },
  { key: "graduation-cap", label: "Education", icon: GraduationCap, group: "Growth" },
  { key: "book-open", label: "Books", icon: BookOpen, group: "Growth" },
  { key: "library", label: "Courses", icon: Library, group: "Growth" },
  { key: "target", label: "Goals", icon: Target, group: "Growth" },
  { key: "rocket", label: "Startup", icon: Rocket, group: "Growth" },
  { key: "trophy", label: "Achievement", icon: Trophy, group: "Growth" },
  { key: "medal", label: "Award", icon: Medal, group: "Growth" },
  { key: "crown", label: "Premium", icon: Crown, group: "Growth" },
  { key: "gem", label: "Luxury", icon: Gem, group: "Growth" },
  // Leisure & misc
  { key: "clapperboard", label: "Entertainment", icon: Clapperboard, group: "Leisure" },
  { key: "gamepad-2", label: "Games", icon: Gamepad2, group: "Leisure" },
  { key: "film", label: "Movies", icon: Film, group: "Leisure" },
  { key: "music", label: "Music", icon: Music, group: "Leisure" },
  { key: "tv", label: "Streaming", icon: Tv, group: "Leisure" },
  { key: "ticket", label: "Events", icon: Ticket, group: "Leisure" },
  { key: "camera", label: "Photography", icon: Camera, group: "Leisure" },
  { key: "palette", label: "Hobbies", icon: Palette, group: "Leisure" },
  { key: "pen-tool", label: "Creative", icon: PenTool, group: "Leisure" },
  { key: "code", label: "Software", icon: Code, group: "Leisure" },
  { key: "sparkles", label: "Personal", icon: Sparkles, group: "Leisure" },
  { key: "star", label: "Favorites", icon: Star, group: "Leisure" },
  { key: "tag", label: "Other", icon: Tag, group: "Leisure" },
  { key: "shapes", label: "General", icon: Shapes, group: "Leisure" },
  { key: "users", label: "Social", icon: Users, group: "Leisure" },
  { key: "calendar", label: "Events", icon: Calendar, group: "Leisure" },
  { key: "clock", label: "Time", icon: Clock, group: "Leisure" },
  { key: "bell", label: "Reminders", icon: Bell, group: "Leisure" },
  { key: "leaf", label: "Nature", icon: Leaf, group: "Leisure" },
  { key: "flower-2", label: "Garden", icon: Flower2, group: "Leisure" },
  { key: "sun", label: "Summer", icon: Sun, group: "Leisure" },
  { key: "moon", label: "Night", icon: Moon, group: "Leisure" },
  { key: "cloud", label: "Cloud", icon: Cloud, group: "Leisure" },
  { key: "waves", label: "Travel leisure", icon: Waves, group: "Leisure" },
  { key: "anchor", label: "Marine", icon: Anchor, group: "Leisure" },
  { key: "lightbulb", label: "Ideas", icon: Lightbulb, group: "Leisure" },
  { key: "folder", label: "Archive", icon: Folder, group: "Leisure" },
  { key: "archive", label: "Storage", icon: Archive, group: "Leisure" },
];

const iconMap = new Map<string, IconComponent>();
for (const option of categoryIconOptions) iconMap.set(option.key, option.icon);
const fallbackIcon: IconComponent = Tag;

/** Resolves a stored category icon key to a Lucide component, or Tag for empty/unknown keys. */
export function resolveCategoryIcon(key: string | null | undefined): IconComponent {
  return iconMap.get((key || "").trim().toLowerCase()) || fallbackIcon;
}

export function isLibraryCategoryIcon(key: string | null | undefined): boolean {
  return iconMap.has((key || "").trim().toLowerCase());
}

/** True for a short emoji/symbol custom icon (rendered directly, not via Lucide). */
export function isEmojiCategoryIcon(key: string | null | undefined): boolean {
  const v = (key || "").trim();
  if (!v || isLibraryCategoryIcon(v)) return false;
  // Up to a few code points; avoid treating arbitrary text or icon keys as emoji.
  return [...v].length <= 4 && !/^[a-z0-9-]+$/i.test(v);
}

/** Converts #rgb/#rrggbb colors to rgba() for soft icon tiles. */
export function hexToRgba(hex: string, alpha = 0.14): string {
  let v = (hex || "").trim();
  if (!v.startsWith("#")) return `rgba(100, 116, 139, ${alpha})`;
  v = v.slice(1);
  if (v.length === 3) v = v.split("").map((c) => c + c).join("");
  if (v.length !== 6) return `rgba(100, 116, 139, ${alpha})`;
  const n = Number.parseInt(v, 16);
  if (!Number.isFinite(n)) return `rgba(100, 116, 139, ${alpha})`;
  return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, ${alpha})`;
}

/** A pleasant default library icon guess from a category name for new categories. */
export function suggestCategoryIcon(name: string): string {
  const q = (name || "").toLowerCase();
  const rules: [RegExp, string][] = [
    [/food|dining|restaurant|meal|lunch|dinner|breakfast/, "utensils"],
    [/coffee|cafe|tea/, "coffee"],
    [/grocer|market|supermarket/, "shopping-cart"],
    [/snack|dessert|sweet/, "popcorn"],
    [/transport|bus|transit|metro|train/, "bus"],
    [/car|taxi|uber|ride/, "car"],
    [/fuel|oil|petrol|gas station/, "fuel"],
    [/travel|trip|tour|vacation|holiday/, "plane"],
    [/flight|air|ticket/, "plane-takeoff"],
    [/hotel|stay|room/, "bed"],
    [/rent|lease/, "key-round"],
    [/mortgage|bank|loan/, "landmark"],
    [/electric|power|energy/, "zap"],
    [/water|utility/, "droplet"],
    [/internet|wifi|broadband|phone|mobile|sim/, "wifi"],
    [/house|home|maintenance|repair/, "house"],
    [/cloth|shirt|fashion|dress/, "shirt"],
    [/electronic|phone|gadget|computer|laptop/, "smartphone"],
    [/health|medical|hospital|doctor/, "heart-pulse"],
    [/medicine|pharma|drug|pill/, "pill"],
    [/gym|fitness|sport|workout/, "dumbbell"],
    [/movie|cinema|film/, "film"],
    [/game|gaming|console/, "gamepad-2"],
    [/music|spotify|song/, "music"],
    [/subscription|stream|netflix|software|app/, "repeat"],
    [/education|school|college|course|tuition|class/, "graduation-cap"],
    [/book|read|library/, "book-open"],
    [/gift|donat|charity|present/, "gift"],
    [/salary|payroll|wage|income/, "banknote"],
    [/business|freelance|client|consult/, "briefcase"],
    [/invest|stock|dividend|crypto|trading/, "trending-up"],
    [/saving|savings|goal|fund/, "piggy-bank"],
    [/insurance|protect/, "shield"],
    [/bill|utility|invoice|tax/, "receipt"],
    [/personal|care|beauty|salon|spa/, "sparkles"],
    [/pet|dog|cat|vet/, "paw-print"],
    [/baby|kid|child|family/, "baby"],
    [/event|concert|festival|party/, "ticket"],
    [/other|misc|general/, "shapes"],
  ];
  for (const [re, key] of rules) {
    if (re.test(q)) return key;
  }
  return "tag";
}
