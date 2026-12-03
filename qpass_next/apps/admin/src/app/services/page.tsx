import { Suspense } from "react"
import { AdminNav } from "@/components/admin-nav"
import { requireAdminScope } from "@/lib/server/admin-scope"
import { ManagementView } from "@/features/management/management-view"

export default async function ServicesPage() {
  const scope = await requireAdminScope()
  return <main className="mx-auto max-w-6xl space-y-5 px-6 py-10">
    <AdminNav scope={scope} />
    <h1 className="text-3xl font-semibold">Services</h1>
    <Suspense fallback={<p role="status">Loading…</p>}><ManagementView resource="services" scope={scope} /></Suspense>
  </main>
}
