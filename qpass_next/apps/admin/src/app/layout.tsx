import { QueryProvider } from "@qms/query/provider"
import { AppThemeProvider } from "@qms/ui/components/app-theme-provider"
import { AppVersionFooter } from "@qms/ui/components/app-version"
import { Geist, Noto_Sans_Myanmar } from "next/font/google"
import type { Metadata } from "next"
import type { ReactNode } from "react"
import { NuqsAdapter } from "nuqs/adapters/next/app"
import "./globals.css"

export const metadata: Metadata = { title: "Admin Portal | QMS" }
const geist = Geist({ variable: "--font-geist-sans", subsets: ["latin"] })
const myanmar = Noto_Sans_Myanmar({ variable: "--font-noto-sans-myanmar", subsets: ["latin", "myanmar"] })

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body className={`${geist.variable} ${myanmar.variable}`}>
        <NuqsAdapter>
          <QueryProvider>
            <AppThemeProvider>
              {children}
              <AppVersionFooter />
            </AppThemeProvider>
          </QueryProvider>
        </NuqsAdapter>
      </body>
    </html>
  )
}
