import { SetupForm } from "@/features/display/setup-form"
import { ThemeToggle } from "@qms/ui/components/theme-toggle"
import { AppVersionFooter } from "@qms/ui/components/app-version"

export default async function SetupPage({
  searchParams,
}: {
  searchParams: Promise<{ view?: string | string[] }>
}) {
  const { view } = await searchParams
  return (
    <>
      <div className="absolute right-4 top-4">
        <ThemeToggle />
      </div>
      <SetupForm destination={view === "queue" ? "/queue" : "/"} />
      <AppVersionFooter />
    </>
  )
}
