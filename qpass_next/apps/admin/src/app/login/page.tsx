import { redirect } from "next/navigation"
import { AdminLoginForm } from "@/features/auth/login-form"

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>
}) {
  const params = await searchParams
  if ("username" in params || "password" in params) redirect("/login")
  return <AdminLoginForm failed={params.failed === "1"} />
}
