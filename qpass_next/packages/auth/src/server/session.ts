import "server-only"

import { randomBytes, timingSafeEqual } from "node:crypto"
import { decodeJwt, EncryptJWT, jwtDecrypt } from "jose"
import { cookies } from "next/headers"
import { z } from "zod"
import { canAccessApplication, principalSchema, type Principal } from "@qms/contracts/auth/principal.schema"
import { backendLoginResponseSchema } from "@qms/contracts/auth/login.schema"
import { upstream } from "./http"

export type Application = "admin" | "cashier" | "display"

const sessionSchema = z.object({
  principal: principalSchema,
  token: z.string().min(1),
  refreshToken: z.string().optional(),
  csrf: z.string().regex(/^[a-f0-9]{64}$/),
})

export function cookieName(application: Application) {
  const prefix = process.env.NODE_ENV === "production" ? "__Host-" : ""
  return prefix + "qms_" + application + "_session"
}

function encryptionKey() {
  const encoded = process.env.SESSION_ENCRYPTION_KEY ?? ""
  if (!/^[A-Za-z0-9_-]{43}$/.test(encoded)) {
    throw new Error("SESSION_ENCRYPTION_KEY must be a 32-byte base64url key")
  }
  const key = Buffer.from(encoded, "base64url")
  if (key.length !== 32 || key.toString("base64url") !== encoded) {
    throw new Error("Invalid session encryption key")
  }
  return key
}

const cookieOptions = {
  httpOnly: true,
  sameSite: "lax" as const,
  secure: process.env.NODE_ENV === "production",
  path: "/",
}

export async function saveSession(application: Application, principal: Principal, token: string, refreshToken?: string) {
  if (!canAccessApplication(principal, application)) throw new Error("Invalid session actor")

  const now = Math.floor(Date.now() / 1000)
  const accessExpiration = decodeJwt(token).exp
  if (!accessExpiration || accessExpiration <= now) throw new Error("Invalid access token expiration")
  const expiration = refreshToken ? now + 12 * 60 * 60 : accessExpiration

  const csrf = randomBytes(32).toString("hex")
  const expirationDate = new Date(expiration * 1000)
  const value = await new EncryptJWT({ principal, token, csrf, refreshToken })
    .setProtectedHeader({ alg: "dir", enc: "A256GCM" })
    .setAudience("qms:" + application)
    .setExpirationTime(expiration)
    .encrypt(encryptionKey())

  if (value.length > 3800) throw new Error("Session exceeds cookie size")
  const jar = await cookies()
  jar.set(cookieName(application), value, { ...cookieOptions, expires: expirationDate })
  return { principal, csrf }
}

export async function readSession(application: Application) {
  const value = (await cookies()).get(cookieName(application))?.value
  if (!value || value.length > 3800) return null
  const key = encryptionKey()
  try {
    const { payload } = await jwtDecrypt(value, key, {
      audience: "qms:" + application,
      keyManagementAlgorithms: ["dir"],
      contentEncryptionAlgorithms: ["A256GCM"],
      requiredClaims: ["exp"],
    })
    const result = sessionSchema.safeParse(payload)
    return result.success && canAccessApplication(result.data.principal, application) ? result.data : null
  } catch {
    return null
  }
}

export async function clearSession(application: Application) {
  const jar = await cookies()
  jar.set(cookieName(application), "", { ...cookieOptions, maxAge: 0 })
}

export async function activeAccessToken(application: Application, session: NonNullable<Awaited<ReturnType<typeof readSession>>>) {
  if ((decodeJwt(session.token).exp ?? 0) > Math.floor(Date.now() / 1000) + 5) return session.token
  if (!session.refreshToken) return (decodeJwt(session.token).exp ?? 0) > Date.now() / 1000 ? session.token : null
  const response = await upstream("/auth/refresh", { method: "POST", body: { refresh_token: session.refreshToken } })
  if (response.status === 401) return null
  if (!response.ok) throw new Error("Session refresh unavailable")
  const { data } = backendLoginResponseSchema.parse(await response.json())
  if (!canAccessApplication(data.principal, application) || data.principal.id !== session.principal.id) return null
  // Cache the renewed access token without extending the login or changing its CSRF token.
  const jar = await cookies()
  const current = jar.get(cookieName(application))?.value
  if (!current) return null
  const key = encryptionKey()
  const { payload } = await jwtDecrypt(current, key, { audience: "qms:" + application, requiredClaims: ["exp"] })
  if (payload.csrf !== session.csrf || !payload.exp) return null
  const value = await new EncryptJWT({ ...payload, principal: data.principal, token: data.access_token })
    .setProtectedHeader({ alg: "dir", enc: "A256GCM" })
    .encrypt(key)
  jar.set(cookieName(application), value, { ...cookieOptions, expires: new Date(payload.exp * 1000) })
  return data.access_token
}

export function validCsrf(request: Request, expected: string) {
  const supplied = request.headers.get("X-CSRF-Token")
  return Boolean(supplied && /^[a-f0-9]{64}$/.test(supplied) && timingSafeEqual(Buffer.from(supplied), Buffer.from(expected)))
}
