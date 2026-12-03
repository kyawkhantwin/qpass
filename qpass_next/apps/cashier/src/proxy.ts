import { NextRequest, NextResponse } from "next/server"

export function proxy(request: NextRequest) {
  const prefix = process.env.NODE_ENV === "production" ? "__Host-" : ""
  if (!request.cookies.has(prefix + "qms_cashier_session")) {
    return NextResponse.redirect(new URL("/login", request.url))
  }
  return NextResponse.next()
}

export const config = { matcher: ["/counter/:path*"] }
