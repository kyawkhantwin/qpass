import { SetupForm } from "@/features/display/setup-form"
import { ThemeToggle } from "@qms/ui/components/theme-toggle"

export default function SetupPage() {
  return (
    <>
      <div className="absolute right-4 top-4">
        <ThemeToggle />
      </div>
      <SetupForm />
    </>
  )
}
