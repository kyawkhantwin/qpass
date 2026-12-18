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
  await page.getByRole("button", { name: "Sign in" }).click()
}

test.use({ trace: "off", screenshot: "off", video: "off" })

test("Go creates, calls, displays, and completes a ticket", async ({ browser, request }) => {
  test.skip(!live, "Requires a dedicated Go and PostgreSQL test fixture.")
  if (!env.backend || !env.admin || !env.adminPassword || !env.operator || !env.operatorPassword ||
      !env.setupCode || !env.kioskId || !env.kioskSecret || !env.branchId || !env.serviceId) {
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
    await expect(cashier.getByText("No active ticket", { exact: true })).toBeVisible()
    await expect(cashier.getByText("No customers are waiting.", { exact: true })).toBeVisible()
    const open = cashier.getByRole("button", { name: "Open counter", exact: true })
    const resume = cashier.getByRole("button", { name: "Resume", exact: true })
    if (await open.isVisible()) await open.click()
    else if (await resume.isVisible()) await resume.click()
    await expect(cashier.getByRole("button", { name: "Call next", exact: true })).toBeEnabled()

    await display.goto(displayOrigin + "/setup")
    await display.getByLabel("Installer setup code").fill(env.setupCode)
    await display.getByRole("button", { name: "Activate display" }).click()
    await expect(display).toHaveURL(displayOrigin + "/")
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
    await cashier.getByRole("button", { name: "Complete service", exact: true }).click()
    await expect(cashier.getByText("No active ticket", { exact: true })).toBeVisible()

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
