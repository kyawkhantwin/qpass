import { AdminNav } from "@/components/admin-nav"
import { PasswordForm } from "@/features/profile/password-form"
import { requireAdminScope } from "@/lib/server/admin-scope"

export default async function ProfilePage() {
  const scope = await requireAdminScope()
  return <main className="mx-auto max-w-6xl space-y-5 px-6 py-10">
    <AdminNav scope={scope} />
    <h1 className="text-3xl font-semibold">Profile</h1>
    <p className="text-muted-foreground">{scope.superAdmin ? "Super administrator" : "Branch administrator"}</p>
    <PasswordForm csrf={scope.csrf} />
  </main>
}
