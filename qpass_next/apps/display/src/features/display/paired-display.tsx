import { redirect } from "next/navigation"
import { readSession } from "@qms/auth/server/session"
import { DisplayScreen } from "./display-screen"

export async function PairedDisplay({ view }: { view: "queue" | "service" }) {
  const session = await readSession("display")
  if (!session || session.principal.actor_type !== "DEVICE") {
    redirect(view === "queue" ? "/setup?view=queue" : "/setup")
  }
  return (
    <DisplayScreen
      branchId={session.principal.branch_id}
      csrf={session.csrf}
      endpoint={process.env.WS_PUBLIC_URL ?? process.env.NEXT_PUBLIC_WS_URL ?? ""}
      view={view}
    />
  )
}
