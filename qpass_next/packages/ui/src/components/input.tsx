import type { ComponentProps } from "react"
import { cn } from "../lib/utils"

export function Input({ className, ...props }: ComponentProps<"input">) {
  return <input {...props} data-slot="input" className={cn("h-10 w-full min-w-0 rounded-md border border-border bg-background px-3 text-base outline-none focus-visible:ring-2 focus-visible:ring-primary aria-invalid:border-red-600 disabled:opacity-50 md:text-sm", className)} />
}
