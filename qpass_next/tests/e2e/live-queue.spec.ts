import { randomUUID } from "node:crypto"
import { expect, test, type Page } from "@playwright/test"

const live = process.env.QMS_RUN_LIVE_E2E === "1"
const env = {
  backend: process.env.QMS_E2E_GO_ORIGIN,
  admin: process.env.QMS_E2E_ADMIN_USERNAME,
  adminPassword: process.env.QMS_E2E_ADMIN_PASSWORD,
  operator: process.env.QMS_E2E_OPERATOR_USERNAME,
  operatorPassword: process.env.QMS_E2E_OPERATOR_PASSWORD,
  setupCode: process.env.QMS_E2E_DISPLAY_CODE,
  kioskId: process.env.QMS_E2E_KIOSK_ID,
  kioskSecret: process.env.QMS_E2E_KIOSK_SECRET,
  branchId: process.env.QMS_E2E_BRANCH_ID,
  serviceId: process.env.QMS_E2E_SERVICE_ID,
}

async function login(page: Page, origin: string, username: string, password: string) {
  await page.goto(origin + "/login")
  await page.getByLabel("Username").fill(username)
  await page.getByLabel("Password").fill(password)
  const response = page.waitForResponse(origin + "/api/auth/login")
  await page.getByRole("button", { name: "Sign in" }).click()
  expect((await response).ok()).toBeTruthy()
  await page.waitForURL((url) => url.pathname !== "/login", { waitUntil: "domcontentloaded" })
}

// Compile the Next dev routes before measuring the interactive path. These
// unauthenticated GETs do not submit credentials or create queue entries.
test.beforeAll(async ({ request }) => {
  if (!live) return
  await Promise.all([
    "3000/api/auth/login", "3000/overview", "3000/api/admin/dashboard",
    "3001/api/auth/login", "3001/counter", "3001/api/realtime/ticket", "3001/api/counter/current",
    "3002/api/session", "3002/", "3002/api/realtime/ticket", "3002/api/display/state",
  ].map((route) => request.get("http://localhost:" + route, { maxRedirects: 0 })))
})

test.use({ trace: "off", screenshot: "off", video: "off" })

test("Go creates, calls, displays, and completes a ticket", async ({ browser, request }) => {
  test.skip(!live, "Requires a dedicated Go and PostgreSQL test fixture.")
  if (!env.backend || !env.admin || !env.adminPassword || !env.operator || !env.operatorPassword ||
      !env.kioskId || !env.kioskSecret || !env.branchId || !env.serviceId) {
    throw new Error("Set all QMS_E2E_* variables listed in the integration documentation.")
  }

  const adminOrigin = "http://localhost:3000"
  const cashierOrigin = "http://localhost:3001"
  const displayOrigin = "http://localhost:3002"
  const adminContext = await browser.newContext()
  const cashierContext = await browser.newContext()
  const displayContext = await browser.newContext()
  try {
    const admin = await adminContext.newPage()
    const cashier = await cashierContext.newPage()
    const display = await displayContext.newPage()

    await login(admin, adminOrigin, env.admin, env.adminPassword)
    await expect(admin).toHaveURL(adminOrigin + "/overview")
    await login(cashier, cashierOrigin, env.operator, env.operatorPassword)
    await expect(cashier).toHaveURL(cashierOrigin + "/counter")
    await expect(cashier.getByRole("region", { name: "Current ticket" }).getByText(/^No ticket assigned to this counter/)).toBeVisible()
    await expect(cashier.getByText("No customers are waiting.", { exact: true })).toBeVisible()
    const open = cashier.getByRole("button", { name: "Open counter", exact: true })
    const resume = cashier.getByRole("button", { name: "Resume", exact: true })
    if (await open.isVisible()) await open.click()
    else if (await resume.isVisible()) await resume.click()
    await expect(cashier.getByRole("button", { name: "Call next", exact: true })).toBeEnabled()

    await display.goto(displayOrigin + "/setup")
    let code = env.setupCode
    if (!code || !/^[0-9a-f]{48}$/.test(code)) {
      const session = await request.post(env.backend + "/api/v1/auth/login", {
        data: { username: env.admin, password: env.adminPassword },
      })
      expect(session.ok()).toBeTruthy()
      const pairing = await request.post(env.backend + "/api/v1/admin/displays/pairing", {
        headers: { Authorization: "Bearer " + (await session.json()).data.access_token },
        data: { branch_id: env.branchId, name: "E2E display" },
      })
      expect(pairing.status()).toBe(201)
      code = String((await pairing.json()).data.code)
    }
    await display.getByLabel("Display setup code").fill(code)
    const activation = display.waitForResponse(displayOrigin + "/api/session")
    await display.getByRole("button", { name: "Activate display" }).click()
    expect((await activation).ok()).toBeTruthy()
    await display.waitForURL(displayOrigin + "/", { waitUntil: "domcontentloaded" })
    await expect(display.getByRole("status", { name: "Live updates connected" })).toBeVisible()

    const loginResponse = await request.post(env.backend + "/api/v1/auth/device/login", {
      data: { device_id: env.kioskId, secret: env.kioskSecret },
    })
    expect(loginResponse.ok()).toBeTruthy()
    const kiosk = await loginResponse.json()
    expect(typeof kiosk.data?.access_token).toBe("string")
    const created = await request.post(env.backend + "/api/v1/kiosk/tickets", {
      headers: { Authorization: "Bearer " + kiosk.data.access_token },
      data: { service_id: env.serviceId, request_id: randomUUID(), priority: 0 },
    })
    expect(created.ok()).toBeTruthy()
    const { data: ticket } = await created.json()
    expect(typeof ticket?.id).toBe("string")
    expect(typeof ticket?.ticket_number).toBe("string")
    await expect(cashier.getByRole("list").getByText(ticket.ticket_number, { exact: true })).toBeVisible()
    const staleSnapshot = await displayContext.request.get(displayOrigin + "/api/display/state")
    expect(staleSnapshot.ok()).toBeTruthy()
    const staleBody = await staleSnapshot.body()
    let releaseSnapshot: () => void = () => undefined
    const blockedSnapshot = new Promise<void>((resolve) => { releaseSnapshot = resolve })
    let sentStale = false
    await display.route("**/api/display/state", async (route) => {
      if (sentStale) {
        await route.continue()
        return
      }
      sentStale = true
      await blockedSnapshot
      await route.fulfill({ contentType: "application/json", body: staleBody })
    })
    const calling = display.locator('[data-stage="calling"] ul:not([aria-hidden])')
    try {
      await cashier.getByRole("button", { name: "Call next", exact: true }).click()
      await expect(calling.getByText(ticket.ticket_number, { exact: true })).toBeVisible()
    } finally {
      releaseSnapshot()
    }
    await expect(calling.getByText(ticket.ticket_number, { exact: true })).toBeVisible()
    await cashier.getByRole("button", { name: "Start service", exact: true }).click()
    const serving = display.locator('[data-stage="serving"] ul:not([aria-hidden])')
    await expect(serving.getByText(ticket.ticket_number, { exact: true })).toBeVisible()
    await expect(calling.getByText(ticket.ticket_number, { exact: true })).toHaveCount(0)
    await display.reload()
    await expect(serving.getByText(ticket.ticket_number, { exact: true })).toBeVisible()
    await expect(display.getByRole("status", { name: "Live updates connected" })).toBeVisible()
    await cashier.getByRole("button", { name: "Complete service", exact: true }).click()
    await expect(serving.getByText(ticket.ticket_number, { exact: true })).toHaveCount(0)
    await expect(cashier.getByRole("region", { name: "Current ticket" }).getByText(/^No ticket assigned to this counter/)).toBeVisible()

    const history = new URL("/api/admin/tickets/" + ticket.id + "/events", adminOrigin)
    history.searchParams.set("branch_id", env.branchId)
    const events = await adminContext.request.get(history.toString())
    expect(events.ok()).toBeTruthy()
    const payload = await events.json()
    expect(payload.data.map((event: { event_type: string }) => event.event_type)).toContain("COMPLETED")
  } finally {
    await Promise.all([adminContext.close(), cashierContext.close(), displayContext.close()])
  }
})
