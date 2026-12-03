import { QueryProvider } from "@qms/query/provider"
import type { Metadata } from "next"
import type { ReactNode } from "react"
import "./globals.css"

export const metadata: Metadata = { title: "Queue Display | QMS" }

export default function RootLayout({ children }: { children: ReactNode }) {
  return <html lang="en" className="dark"><body><QueryProvider sessionPage="/setup">{children}</QueryProvider></body></html>
}
