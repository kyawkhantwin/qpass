import { cn } from "../lib/utils"

export function ConnectionIndicator({
  label,
  tone = "neutral",
  compactOnMobile = false,
}: {
  label: string
  tone?: "neutral" | "positive" | "warning" | "negative"
  compactOnMobile?: boolean
}) {
  const colors = {
    neutral: "bg-muted text-muted-foreground",
    positive: "bg-success/10 text-success",
    warning: "bg-warning/15 text-warning",
    negative: "bg-destructive/10 text-destructive",
  }
  return (
    <span
      role="status"
      aria-label={label}
      title={label}
      className={cn(
        "inline-flex shrink-0 items-center gap-2 rounded-full px-3 py-1 text-xs font-medium",
        colors[tone],
      )}
    >
      <span className="size-1.5 rounded-full bg-current" aria-hidden="true" />
      <span className={cn(compactOnMobile && "hidden sm:inline")}>{label}</span>
    </span>
  )
}
