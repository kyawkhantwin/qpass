import { z } from "zod"
import { apiSuccessSchema } from "@qms/contracts/common/api.schema"
import { loginSchema } from "@qms/contracts/auth/login.schema"
import { principalSchema } from "@qms/contracts/auth/principal.schema"
import { request } from "../browser"

const publicSession = apiSuccessSchema(z.object({ principal: principalSchema, csrf: z.string() }))

export function signIn(input: z.input<typeof loginSchema>) {
  return request("/api/auth/login", publicSession, { method: "POST", json: input })
}

export function signOut(csrfToken: string) {
  return request("/api/auth/logout", apiSuccessSchema(z.null()), { method: "POST", csrfToken })
}

export function changePassword({ csrf, current_password, new_password }: { csrf: string; current_password: string; new_password: string }) {
  return request("/api/auth/change-password", apiSuccessSchema(z.null()), {
    method: "POST", csrfToken: csrf, json: { current_password, new_password },
  })
}
