# PayUp Design System

The category-standard fintech look, held to Revolut / Wise craft. Balance first, calm surfaces, one confident brand colour. Product truth and voice live in [PRODUCT.md](PRODUCT.md).

## Tokens (src/index.css)
- **Ground and surfaces:** cool off-white `--background` with white `--card`/`--popover`. In dark mode they are deep ink-violet surfaces.
- **Brand:** violet `--primary` (≈ #5b43ee in light mode, a lighter violet in dark mode). Use it for primary actions, focus rings, selection, carets and form accents.
- **Money:** `--owed` (green, positive or owed to you) and `--owes` (coral, negative or you owe), used as `text-owed`, `bg-owes/10` and so on. Always pair them with a +/− sign and a word, never colour alone.
- **Logo accent:** `--brand-coin` (lime). Use it only in the logo.
- **Shape:** `--radius: 1rem`. Buttons are pill or rounded, and cards are `rounded-2xl`. A card has a border or a shadow, never both, and cards never nest.
- **Type:** Figtree Variable. Money uses `tabular-nums` and `font-semibold tracking-tight`. The hero balance is `text-5xl`, page titles are `text-2xl` to `text-3xl`, section headings are `text-lg`.
- **Dark mode:** follows `prefers-color-scheme`. There is no toggle. `color-scheme: light dark` is set on `:root`, and the `dark:` variant maps to the media query. Never hard-code hex colours in components.

## Patterns
- **Lists:** rows inside one bordered card, separated by `divide-y divide-border`. Amounts are right-aligned.
- **Group screen:** title, then the signed hero balance, then the actions (Add expense as primary; Scan receipt and Settle up as outline), then the Expenses / Balances / History tabs.
- **Touch and accessibility:** 44px minimum touch targets (`h-11` / `min-h-11`), visible focus rings, and `text-balance` on headings.
- **Voice:** playful in headings and empty states ("pay up, bro"). Numbers, confirmations and errors stay plain.
- **Icons:** lucide-react only. No emoji as icons.

## Logo
`public/favicon.svg` is the master mark: a white stroked "P" on a violet tile (#5b43ee) with a lime coin (#b6f36a), reading as "P." for "pay up". `src/components/Logo.tsx` renders the same mark inline, with or without the wordmark. Rasters (`favicon.ico`, `icon-192/512.png`, `apple-touch-icon.png`, `icon-maskable-512.png` from `icon-maskable.svg`) are generated from the SVGs with ImageMagick. Regenerate them if the mark changes.
