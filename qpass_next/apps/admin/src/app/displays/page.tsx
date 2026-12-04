import { Suspense } from "react"
import { AdminNav } from "@/components/admin-nav"
import { DisplayPairing } from "@/features/displays/display-pairing"
import { requireAdminScope } from "@/lib/server/admin-scope"

export default async function DisplaysPage() {
  const scope = await requireAdminScope()
  return (
    <main className="mx-auto max-w-6xl space-y-5 px-6 py-10">
      <AdminNav scope={scope} />
      <h1 className="text-3xl font-semibold">Displays</h1>
      <Suspense fallback={<p role="status">Loading branches…</p>}>
        <DisplayPairing scope={scope} />
      </Suspense>
    </main>
  )
}
