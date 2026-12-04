"use client"

import { createContext, useContext, useEffect, useState, type ReactNode } from "react"
import { Toaster } from "./sonner"

type Theme = "light" | "dark"
const ThemeContext = createContext<{ resolvedTheme: Theme; setTheme: (theme: Theme) => void }>({
  resolvedTheme: "light",
  setTheme: () => {},
})

export function useAppTheme() {
  return useContext(ThemeContext)
}

export function AppThemeProvider({
  children,
  forcedTheme,
}: {
  children: ReactNode
  forcedTheme?: "light" | "dark"
}) {
  const [resolvedTheme, setResolvedTheme] = useState<Theme>(forcedTheme ?? "light")
  useEffect(() => {
    const system = window.matchMedia("(prefers-color-scheme: dark)")
    const sync = () => {
      let saved: string | null = null
      try { saved = localStorage.getItem("theme") } catch {}
      const theme = forcedTheme ?? (saved === "light" || saved === "dark" ? saved : system.matches ? "dark" : "light")
      document.documentElement.classList.toggle("dark", theme === "dark")
      setResolvedTheme(theme)
    }
    sync()
    system.addEventListener("change", sync)
    return () => system.removeEventListener("change", sync)
  }, [forcedTheme])

  function setTheme(theme: Theme) {
    if (forcedTheme) return
    try { localStorage.setItem("theme", theme) } catch {}
    document.documentElement.classList.toggle("dark", theme === "dark")
    setResolvedTheme(theme)
  }

  return (
    <ThemeContext.Provider value={{ resolvedTheme, setTheme }}>
      {children}
      <Toaster />
    </ThemeContext.Provider>
  )
}
