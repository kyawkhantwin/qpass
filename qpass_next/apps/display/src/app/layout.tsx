import { QueryProvider } from "@qms/query/provider"
import { AppThemeProvider } from "@qms/ui/components/app-theme-provider"
import { Geist, Noto_Sans_Myanmar } from "next/font/google"
import type { Metadata } from "next"
import type { ReactNode } from "react"
import "./globals.css"

export const metadata: Metadata = { title: "Queue Display | QMS" }
const geist = Geist({ variable: "--font-geist-sans", subsets: ["latin"] })
const myanmar = Noto_Sans_Myanmar({ variable: "--font-noto-sans-myanmar", subsets: ["latin", "myanmar"] })

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" className="dark" suppressHydrationWarning>
      <body className={`${geist.variable} ${myanmar.variable}`}>
        <QueryProvider sessionPage="/setup">
          <AppThemeProvider defaultTheme="dark">{children}</AppThemeProvider>
        </QueryProvider>
      </body>
    </html>
  )
}
