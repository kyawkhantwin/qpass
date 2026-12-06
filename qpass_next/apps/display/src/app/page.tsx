import { redirect } from "next/navigation"
import { readSession } from "@qms/auth/server/session"
import { DisplayScreen } from "@/features/display/display-screen"

export default async function DisplayPage() {
  const session = await readSession("display")
  if (!session || session.principal.actor_type !== "DEVICE") redirect("/setup")
  return <DisplayScreen branchId={session.principal.branch_id} csrf={session.csrf} endpoint={process.env.WS_PUBLIC_URL ?? process.env.NEXT_PUBLIC_WS_URL ?? ""} />
}
