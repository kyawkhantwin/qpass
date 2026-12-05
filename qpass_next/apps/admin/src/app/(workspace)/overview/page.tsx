import { Suspense } from "react"
import { OperationsView } from "@/features/operations/operations-view"
import { requireAdminScope } from "@/lib/server/admin-scope"

export default async function Page() {
  const scope = await requireAdminScope()
  return <section className="space-y-5">
    <h1 className="text-3xl font-semibold">Overview</h1>
    <Suspense fallback={<p role="status">Loading…</p>}><OperationsView mode="overview" scope={scope} /></Suspense>
  </section>
}
