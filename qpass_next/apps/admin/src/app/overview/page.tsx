import { Suspense } from "react"
import { AdminNav } from "@/components/admin-nav"
import { OperationsView } from "@/features/operations/operations-view"
import { requireAdminScope } from "@/lib/server/admin-scope"

export default async function Page() {
  const scope = await requireAdminScope()
  return <main className="mx-auto max-w-6xl space-y-5 px-6 py-10">
    <AdminNav scope={scope} />
    <h1 className="text-3xl font-semibold">Overview</h1>
    <Suspense fallback={<p role="status">Loading…</p>}><OperationsView mode="overview" scope={scope} /></Suspense>
  </main>
}
