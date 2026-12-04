"use client"

import { Moon, Sun } from "lucide-react"
import { useAppTheme } from "./app-theme-provider"
import { Button } from "./button"

export function ThemeToggle() {
  const { resolvedTheme, setTheme } = useAppTheme()
  const dark = resolvedTheme === "dark"
  return (
    <Button
      type="button"
      variant="outline"
      size="icon"
      aria-label={`Switch to ${dark ? "light" : "dark"} theme`}
      title={`Switch to ${dark ? "light" : "dark"} theme`}
      onClick={() => setTheme(dark ? "light" : "dark")}
    >
      {dark ? <Sun aria-hidden="true" className="size-4" /> : <Moon aria-hidden="true" className="size-4" />}
      <span className="sr-only">Toggle color theme</span>
    </Button>
  )
}
