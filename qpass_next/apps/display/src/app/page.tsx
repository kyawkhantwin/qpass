import { redirect } from "next/navigation"
import { PairedDisplay } from "@/features/display/paired-display"

export default async function DisplayPage({
  searchParams,
}: {
  searchParams: Promise<{ view?: string | string[] }>
}) {
  const { view } = await searchParams
  if (view === "queue") redirect("/queue")
  return <PairedDisplay view="service" />
}
