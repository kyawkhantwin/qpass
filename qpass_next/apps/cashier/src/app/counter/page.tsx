import { redirect } from "next/navigation"
import { readSession } from "@qms/auth/server/session"
import { CounterWorkspace } from "@/features/counter/counter-workspace"

export default async function CounterPage() {
  const session = await readSession("cashier")
  if (!session) redirect("/login")
  return <CounterWorkspace scope={session.principal.id} csrf={session.csrf} endpoint={process.env.WS_PUBLIC_URL ?? process.env.NEXT_PUBLIC_WS_URL ?? ""} />
}
