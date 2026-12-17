import { QueryProvider } from "@qms/query/provider"
import { AppThemeProvider } from "@qms/ui/components/app-theme-provider"
import { AppVersion } from "@qms/ui/components/app-version"
import { version } from "../../package.json"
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
              <div className="flex min-h-svh flex-col [--qpass-footer-height:2.5rem]">
                <div className="flex-1">{children}</div>
                <footer className="flex h-[var(--qpass-footer-height)] items-center justify-end border-t border-border px-4">
                  <AppVersion version={version} />
                </footer>
              </div>
            </AppThemeProvider>
          </QueryProvider>
        </NuqsAdapter>
      </body>
    </html>
  )
}
