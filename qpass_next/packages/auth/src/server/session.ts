import "server-only"

import { randomBytes, timingSafeEqual } from "node:crypto"
import { decodeJwt, EncryptJWT, jwtDecrypt } from "jose"
import { cookies } from "next/headers"
import { z } from "zod"
import { canAccessApplication, principalSchema, type Principal } from "@qms/contracts/auth/principal.schema"

export type Application = "admin" | "cashier" | "display"

const sessionSchema = z.object({
  principal: principalSchema,
  token: z.string().min(1),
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

export async function saveSession(application: Application, principal: Principal, token: string) {
  if (!canAccessApplication(principal, application)) throw new Error("Invalid session actor")

  // The access token arrived directly from Go. Its expiration caps the local session.
  const expiration = decodeJwt(token).exp
  if (!expiration || expiration <= Math.floor(Date.now() / 1000)) throw new Error("Invalid access token expiration")

  const csrf = randomBytes(32).toString("hex")
  const expirationDate = new Date(expiration * 1000)
  const value = await new EncryptJWT({ principal, token, csrf })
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

export function validCsrf(request: Request, expected: string) {
  const supplied = request.headers.get("X-CSRF-Token")
  return Boolean(supplied && /^[a-f0-9]{64}$/.test(supplied) && timingSafeEqual(Buffer.from(supplied), Buffer.from(expected)))
}
