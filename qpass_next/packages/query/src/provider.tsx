"use client"

import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { ApiError } from "@qms/api-client/core/error"
import { useEffect, type ReactNode } from "react"
import { SESSION_EXPIRED_EVENT } from "@qms/api-client/browser"
import { ReactQueryDevtools } from "@tanstack/react-query-devtools"

let browserQueryClient: QueryClient | undefined

function makeQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        refetchOnReconnect: true,
        refetchOnWindowFocus: true,
        retry: (count, error) => !(error instanceof ApiError && error.status < 500) && count < 2,
        retryDelay: (count, error) =>
          error instanceof ApiError && error.retryAfterMs !== undefined
            ? Math.min(60_000, error.retryAfterMs)
            : Math.min(30_000, 1000 * 2 ** count),
      },
      mutations: { retry: false },
    },
  })
}

export function QueryProvider({
  children,
  sessionPage = "/login",
}: {
  children: ReactNode
  sessionPage?: string
}) {
  const client =
    typeof window === "undefined" ? makeQueryClient() : (browserQueryClient ??= makeQueryClient())
  useEffect(() => {
    let expiring = false
    const expire = () => {
      if (expiring || window.location.pathname === sessionPage) return
      expiring = true
      void client.cancelQueries()
      client.clear()
      window.location.replace(sessionPage)
    }
    window.addEventListener(SESSION_EXPIRED_EVENT, expire)
    return () => window.removeEventListener(SESSION_EXPIRED_EVENT, expire)
  }, [client, sessionPage])
  return (
    <QueryClientProvider client={client}>
      {children}
      {process.env.NODE_ENV === "development" && (
        <ReactQueryDevtools buttonPosition="bottom-right" initialIsOpen={false} />
      )}
    </QueryClientProvider>
  )
}
