import { SetupForm } from "@/features/display/setup-form"
import { ThemeToggle } from "@qms/ui/components/theme-toggle"
import { AppVersion } from "@qms/ui/components/app-version"
import { version } from "../../../package.json"

export default async function SetupPage({
  searchParams,
}: {
  searchParams: Promise<{ view?: string | string[] }>
}) {
  const { view } = await searchParams
  return (
    <div className="[--qpass-footer-height:2.5rem]">
      <div className="absolute right-4 top-4">
        <ThemeToggle />
      </div>
      <SetupForm destination={view === "queue" ? "/queue" : "/"} />
      <footer className="flex h-[var(--qpass-footer-height)] items-center justify-center border-t border-border px-4">
        <AppVersion version={version} />
      </footer>
    </div>
  )
}
