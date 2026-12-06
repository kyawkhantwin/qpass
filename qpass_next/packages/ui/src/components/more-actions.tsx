"use client"

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type MouseEvent,
  type ReactNode,
} from "react"
import { MoreHorizontal } from "lucide-react"
import { cn } from "../lib/utils"

type MenuPosition = {
  top?: number
  bottom?: number
  right: number
}

const MoreActionsContext = createContext<{ close: () => void } | null>(null)

export function MoreActions({
  children,
  destructive,
  label = "More actions",
}: {
  children: ReactNode
  destructive?: ReactNode
  label?: string
}) {
  const [open, setOpen] = useState(false)
  const [position, setPosition] = useState<MenuPosition | null>(null)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)

  const close = useCallback((restoreFocus = false) => {
    setOpen(false)
    if (restoreFocus) triggerRef.current?.focus()
  }, [])

  const updatePosition = useCallback(() => {
    const trigger = triggerRef.current
    if (!trigger) return
    const rect = trigger.getBoundingClientRect()
    const gap = 4
    const margin = 8
    const menuHeight = menuRef.current?.offsetHeight ?? 0
    const spaceBelow = window.innerHeight - rect.bottom - margin
    const openUpward = menuHeight > 0 && spaceBelow < menuHeight + gap && rect.top - margin > spaceBelow
    const right = Math.max(margin, window.innerWidth - rect.right)

    setPosition(
      openUpward
        ? { bottom: Math.max(margin, window.innerHeight - rect.top + gap), right }
        : { top: Math.min(window.innerHeight - margin, rect.bottom + gap), right },
    )
  }, [])

  useLayoutEffect(() => {
    if (!open) {
      setPosition(null)
      return
    }
    updatePosition()
  }, [open, updatePosition])

  useEffect(() => {
    if (!open) return

    function closeFromOutside(event: PointerEvent) {
      if (!(event.target instanceof Node)) return
      if (triggerRef.current?.contains(event.target) || menuRef.current?.contains(event.target)) return
      close()
    }

    function closeOnEscape(event: KeyboardEvent) {
      if (event.key === "Escape") close(true)
    }

    function closeOnViewportChange() {
      close()
    }

    document.addEventListener("pointerdown", closeFromOutside)
    document.addEventListener("keydown", closeOnEscape)
    window.addEventListener("resize", closeOnViewportChange)
    window.addEventListener("scroll", closeOnViewportChange, true)
    return () => {
      document.removeEventListener("pointerdown", closeFromOutside)
      document.removeEventListener("keydown", closeOnEscape)
      window.removeEventListener("resize", closeOnViewportChange)
      window.removeEventListener("scroll", closeOnViewportChange, true)
    }
  }, [open, close])

  return (
    <MoreActionsContext.Provider value={{ close: () => close() }}>
      <div className="inline-block text-left">
        <button
          ref={triggerRef}
          type="button"
          aria-label={label}
          title={label}
          aria-expanded={open}
          aria-haspopup="menu"
          onClick={() => setOpen((current) => !current)}
          className="grid size-11 cursor-pointer place-items-center rounded-md border border-transparent text-muted-foreground hover:border-border hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          <MoreHorizontal aria-hidden="true" className="size-5" />
        </button>
        {open && (
          <div
            ref={menuRef}
            role="group"
            aria-label={label}
            style={{
              right: position?.right ?? 8,
              top: position?.top,
              bottom: position?.bottom,
              visibility: position ? "visible" : "hidden",
            }}
            className="fixed z-50 grid min-w-44 max-w-[calc(100vw-1rem)] gap-1 rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-lg"
          >
            {children}
            {destructive && (
              <>
                <div role="separator" className="my-1 border-t border-border" />
                {destructive}
              </>
            )}
          </div>
        )}
      </div>
    </MoreActionsContext.Provider>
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
  const menu = useContext(MoreActionsContext)

  function select(_event: MouseEvent<HTMLButtonElement>) {
    menu?.close()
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
