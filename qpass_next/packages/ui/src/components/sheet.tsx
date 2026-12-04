"use client"

import * as Dialog from "@radix-ui/react-dialog"
import type { ComponentProps } from "react"
import { cn } from "../lib/utils"

export const Sheet = Dialog.Root
export const SheetTrigger = Dialog.Trigger
export const SheetTitle = Dialog.Title
export const SheetDescription = Dialog.Description

export function SheetContent({ className, children, ...props }: ComponentProps<typeof Dialog.Content>) {
  return (
    <Dialog.Portal>
      <Dialog.Overlay className="fixed inset-0 z-40 bg-foreground/45" />
      <Dialog.Content
        {...props}
        data-slot="sheet-content"
        className={cn(
          "fixed inset-y-0 right-0 z-50 w-full max-w-lg overflow-y-auto border-l border-border bg-popover p-4 text-left text-popover-foreground shadow-lg sm:p-6",
          className,
        )}
      >
        {children}
      </Dialog.Content>
    </Dialog.Portal>
  )
}
