import { cn } from "@/lib/utils"

export function Logo({
  className,
  withWordmark = true,
}: {
  className?: string
  withWordmark?: boolean
}) {
  const mark = (
    <svg
      viewBox="0 0 32 32"
      className={cn("size-7", className)}
      {...(withWordmark ? { "aria-hidden": true } : { role: "img", "aria-label": "PayUp" })}
    >
      <rect width="32" height="32" rx="9" fill="#5b43ee" />
      <path
        d="M11.5 24.5V8h6a5.5 5.5 0 0 1 0 11h-6"
        fill="none"
        stroke="#fff"
        strokeWidth="4"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <circle cx="23.5" cy="23.5" r="3.25" fill="#b6f36a" />
    </svg>
  )
  if (!withWordmark) return mark
  return (
    <span className="inline-flex items-center gap-2 text-lg font-semibold tracking-tight">
      {mark}
      <span>PayUp</span>
    </span>
  )
}
