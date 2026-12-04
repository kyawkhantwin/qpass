"use client"

import * as Primitive from "@radix-ui/react-dialog"
import type { ComponentProps } from "react"
import { cn } from "../lib/utils"

export const Dialog = Primitive.Root
export const DialogTitle = Primitive.Title
export const DialogDescription = Primitive.Description

export function DialogContent({ className, ...props }: ComponentProps<typeof Primitive.Content>) {
  return (
    <Primitive.Portal>
      <Primitive.Overlay className="fixed inset-0 z-40 bg-foreground/45" />
      <Primitive.Content
        {...props}
        className={cn(
          "fixed left-1/2 top-1/2 z-50 max-h-[90dvh] w-[calc(100%-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-xl border border-border bg-popover p-4 text-left text-popover-foreground shadow-lg sm:p-6",
          className,
        )}
      />
    </Primitive.Portal>
  )
}
