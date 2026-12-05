"use client"

import { useEffect, useRef, type MouseEvent, type ReactNode } from "react"
import { MoreHorizontal } from "lucide-react"
import { cn } from "../lib/utils"

export function MoreActions({
  children,
  destructive,
  label = "More actions",
}: {
  children: ReactNode
  destructive?: ReactNode
  label?: string
}) {
  const root = useRef<HTMLDetailsElement>(null)
  useEffect(() => {
    function closeFromOutside(event: PointerEvent) {
      if (event.target instanceof Node && !root.current?.contains(event.target)) {
        root.current?.removeAttribute("open")
      }
    }
    function closeOnEscape(event: KeyboardEvent) {
      if (event.key === "Escape" && root.current?.open) {
        root.current.open = false
        root.current.querySelector("summary")?.focus()
      }
    }
    document.addEventListener("pointerdown", closeFromOutside)
    document.addEventListener("keydown", closeOnEscape)
    return () => {
      document.removeEventListener("pointerdown", closeFromOutside)
      document.removeEventListener("keydown", closeOnEscape)
    }
  }, [])
  return (
    <details ref={root} className="relative inline-block text-left">
      <summary
        aria-label={label}
        title={label}
        className="grid size-11 cursor-pointer list-none place-items-center rounded-md border border-transparent text-muted-foreground hover:border-border hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring [&::-webkit-details-marker]:hidden"
      >
        <MoreHorizontal aria-hidden="true" className="size-5" />
      </summary>
      <div
        role="group"
        aria-label={label}
        className="absolute right-0 z-30 mt-1 grid min-w-44 gap-1 rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-lg"
      >
        {children}
        {destructive && (
          <>
            <div role="separator" className="my-1 border-t border-border" />
            {destructive}
          </>
        )}
      </div>
    </details>
  )
}

export function MoreActionItem({
  children,
  onSelect,
  destructive = false,
  disabled = false,
}: {
  children: ReactNode
  onSelect: () => void
  destructive?: boolean
  disabled?: boolean
}) {
  function select(event: MouseEvent<HTMLButtonElement>) {
    event.currentTarget.closest("details")?.removeAttribute("open")
    onSelect()
  }

  return (
    <button
      type="button"
      disabled={disabled}
      onClick={select}
      className={cn(
        "flex min-h-10 items-center rounded-md px-3 text-left text-sm hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring disabled:pointer-events-none disabled:opacity-50",
        destructive && "text-destructive hover:bg-destructive/10",
      )}
    >
      {children}
    </button>
  )
}
