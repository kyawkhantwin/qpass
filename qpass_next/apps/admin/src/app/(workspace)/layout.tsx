import type { ReactNode } from "react"
import { AdminNav } from "@/components/admin-nav"
import { requireAdminScope } from "@/lib/server/admin-scope"

export default async function WorkspaceLayout({ children }: { children: ReactNode }) {
  const scope = await requireAdminScope()

  return (
    <main data-admin-shell className="min-h-screen space-y-5 px-4 pb-10 pt-0">
      <AdminNav scope={scope} />
      <div className="w-full space-y-5">{children}</div>
    </main>
  )
}
