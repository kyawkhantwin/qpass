import "server-only"

import { backendLoginResponseSchema, changePasswordSchema, loginSchema } from "@qms/contracts/auth/login.schema"
import { canAccessApplication } from "@qms/contracts/auth/principal.schema"
import { failure, json, readJson, trustedOrigin, upstream, upstreamFailure } from "./http"
import { activeAccessToken, clearSession, readSession, saveSession, validCsrf, type Application } from "./session"

export function staffAuthRoutes(application: Exclude<Application, "display">, allowForm = false) {
  return {
    async login(request: Request) {
      if (!trustedOrigin(request)) return failure(403, "ORIGIN_DENIED", "Request origin denied.")
      let input: unknown
      try {
        input = await readJson(request, undefined, allowForm)
      } catch (error) {
        if (error instanceof RangeError) return failure(413, "BODY_TOO_LARGE", "Request body is too large.")
        throw error
      }
      const parsed = loginSchema.safeParse(input)
      if (!parsed.success) return failure(422, "INVALID_LOGIN", "Enter a valid username and password.")
      try {
        const response = await upstream("/auth/login", { method: "POST", body: parsed.data, signal: request.signal })
        if (!response.ok) return upstreamFailure(response)
        const login = backendLoginResponseSchema.safeParse(await response.json().catch(() => null))
        if (!login.success) return failure(502, "INVALID_API_RESPONSE", "Invalid login response.")
        const { access_token, principal, refresh_token } = login.data.data
        if (!canAccessApplication(principal, application)) return failure(403, "ROLE_DENIED", "This account cannot access this portal.")
        const session = await saveSession(application, principal, access_token, refresh_token)
        return json({ success: true, data: session })
      } catch {
        return failure(503, "LOGIN_UNAVAILABLE", "Sign-in is temporarily unavailable.")
      }
    },
    async me() {
      const session = await readSession(application)
      if (!session) return failure(401, "AUTH_REQUIRED", "Sign in to continue.")
      return json({ success: true, data: { principal: session.principal, csrf: session.csrf } })
    },
    async changePassword(request: Request) {
      if (!trustedOrigin(request)) return failure(403, "ORIGIN_DENIED", "Request origin denied.")
      const session = await readSession(application)
      if (!session) return failure(401, "AUTH_REQUIRED", "Sign in to continue.")
      if (!validCsrf(request, session.csrf)) return failure(403, "CSRF_DENIED", "Request validation failed.")
      try {
        const parsed = changePasswordSchema.safeParse(await readJson(request))
        if (!parsed.success) return failure(422, "INVALID_PASSWORD", "Enter a valid current and new password.")
        const token = await activeAccessToken(application, session)
        if (!token) return failure(401, "AUTH_REQUIRED", "Sign in to continue.")
        const response = await upstream("/auth/change-password", { method: "POST", token, body: parsed.data, signal: request.signal })
        if (response.ok || response.status === 401) await clearSession(application)
        if (!response.ok) return upstreamFailure(response)
        return json({ success: true, data: null })
      } catch (error) {
        if (error instanceof RangeError) return failure(413, "BODY_TOO_LARGE", "Request body is too large.")
        return failure(503, "BACKEND_UNAVAILABLE", "Password change is temporarily unavailable.")
      }
    },
    async logout(request: Request) {
      if (!trustedOrigin(request)) return failure(403, "ORIGIN_DENIED", "Request origin denied.")
      const session = await readSession(application)
      if (session && !validCsrf(request, session.csrf)) return failure(403, "CSRF_DENIED", "Request validation failed.")
      if (session?.refreshToken) {
        try {
          const response = await upstream("/auth/revoke-refresh", { method: "POST", body: { refresh_token: session.refreshToken } })
          if (!response.ok) return upstreamFailure(response)
        } catch {
          return failure(503, "BACKEND_UNAVAILABLE", "Sign-out is temporarily unavailable.")
        }
      }
      await clearSession(application)
      return json({ success: true, data: null })
    },
  }
}
