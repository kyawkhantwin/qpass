import { Suspense } from "react"
import { DisplayPairing } from "@/features/displays/display-pairing"
import { requireAdminScope } from "@/lib/server/admin-scope"

export default async function DisplaysPage() {
  const scope = await requireAdminScope()
  return (
    <section className="space-y-5">
      <h1 className="text-3xl font-semibold">Displays</h1>
      <Suspense fallback={<p role="status">Loading branches…</p>}>
        <DisplayPairing scope={scope} />
      </Suspense>
    </section>
  )
}
