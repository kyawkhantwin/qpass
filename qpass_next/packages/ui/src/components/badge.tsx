import type { ComponentProps } from "react"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "../lib/utils"

const variants = cva("inline-flex items-center rounded-md border px-2 py-0.5 text-xs font-medium", {
  variants: {
    variant: {
      default: "border-transparent bg-primary text-primary-foreground",
      outline: "border-border bg-background",
      secondary: "border-transparent bg-muted text-muted-foreground",
      waiting: "border-border bg-muted text-muted-foreground",
      called: "border-primary/20 bg-primary/10 text-primary",
      serving: "border-warning/30 bg-warning/15 text-warning",
      completed: "border-success/30 bg-success/10 text-success",
      skipped: "border-warning/30 bg-warning/15 text-warning",
      cancelled: "border-destructive/30 bg-destructive/10 text-destructive",
    },
  },
  defaultVariants: { variant: "default" },
})

export function Badge({
  className,
  variant,
  ...props
}: ComponentProps<"span"> & VariantProps<typeof variants>) {
  return <span {...props} data-slot="badge" className={cn(variants({ variant }), className)} />
}
