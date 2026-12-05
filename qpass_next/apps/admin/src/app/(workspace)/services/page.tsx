import { Suspense } from "react"
import { requireAdminScope } from "@/lib/server/admin-scope"
import { ManagementView } from "@/features/management/management-view"

export default async function ServicesPage() {
  const scope = await requireAdminScope()
  return <section className="space-y-5">
    <Suspense fallback={<p role="status">Loading…</p>}><ManagementView resource="services" scope={scope} /></Suspense>
  </section>
}
