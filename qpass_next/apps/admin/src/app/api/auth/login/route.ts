import { staffAuthRoutes } from "@qms/auth/server/auth-routes"

const { login } = staffAuthRoutes("admin", true)

export async function POST(request: Request) {
  const isForm = request.headers.get("Content-Type")?.split(";")[0]?.trim().toLowerCase() ===
    "application/x-www-form-urlencoded"
  const result = await login(request)
  if (!isForm) return result

  const headers = new Headers(result.headers)
  headers.delete("Content-Type")
  headers.set("Location", result.ok ? "/overview" : "/login?failed=1")
  return new Response(null, { status: 303, headers })
}
