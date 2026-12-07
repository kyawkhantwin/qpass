import { Suspense } from "react"
import { requireAdminScope } from "@/lib/server/admin-scope"
import { ManagementView } from "@/features/management/management-view"
import { ProtectedManagementGate, hasManagementAccess } from "@/lib/server/management-access"

export default async function ServicesPage({ searchParams }: { searchParams: Promise<{ access?: string }> }) {
  const scope = await requireAdminScope()
  if (!(await hasManagementAccess(scope.csrf))) return <ProtectedManagementGate destination="/services" denied={(await searchParams).access === "denied"} />
  return <section className="space-y-5">
    <Suspense fallback={<p role="status">Loading…</p>}><ManagementView resource="services" scope={scope} /></Suspense>
  </section>
}
