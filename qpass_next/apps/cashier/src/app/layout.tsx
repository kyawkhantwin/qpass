import { QueryProvider } from "@qms/query/provider"
import type { Metadata } from "next"
import type { ReactNode } from "react"
import "./globals.css"

export const metadata: Metadata = { title: "Counter Portal | QMS" }

export default function RootLayout({ children }: { children: ReactNode }) {
  return <html lang="en"><body><QueryProvider>{children}</QueryProvider></body></html>
}
