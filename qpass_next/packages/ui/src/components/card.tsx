import type { ComponentProps } from "react"
import { cn } from "../lib/utils"

export function Card({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      {...props}
      data-slot="card"
      className={cn(
        "flex flex-col gap-4 rounded-xl border border-border bg-card py-5 text-card-foreground shadow-sm",
        className,
      )}
    />
  )
}

export function CardHeader({ className, ...props }: ComponentProps<"div">) {
  return <div {...props} data-slot="card-header" className={cn("grid gap-1 px-5", className)} />
}

export function CardTitle({ className, ...props }: ComponentProps<"h2">) {
  return <h2 {...props} data-slot="card-title" className={cn("font-semibold", className)} />
}

export function CardDescription({ className, ...props }: ComponentProps<"p">) {
  return (
    <p {...props} data-slot="card-description" className={cn("text-sm text-muted-foreground", className)} />
  )
}

export function CardContent({ className, ...props }: ComponentProps<"div">) {
  return <div {...props} data-slot="card-content" className={cn("px-5", className)} />
}
