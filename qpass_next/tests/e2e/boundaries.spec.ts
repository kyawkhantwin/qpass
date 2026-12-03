import { expect, test } from "@playwright/test"

const admin = "http://localhost:3000"
const cashier = "http://localhost:3001"
const display = "http://localhost:3002"

test("private pages require application-specific authentication", async ({ page }) => {
  await page.goto(admin + "/overview")
  await expect(page).toHaveURL(admin + "/login")
  await expect(page.getByRole("heading", { name: "Admin Portal" })).toBeVisible()
  await page.goto(cashier + "/counter")
  await expect(page).toHaveURL(cashier + "/login")
  await expect(page.getByRole("heading", { name: "Counter Portal" })).toBeVisible()
  await page.goto(display)
  await expect(page).toHaveURL(display + "/setup")
  await expect(page.getByRole("heading", { name: "Display setup" })).toBeVisible()
})

test("protected BFF reads return 401 with no-store", async ({ request }) => {
  for (const url of [admin + "/api/admin/branches", cashier + "/api/counter/me", display + "/api/display/state"]) {
    const response = await request.get(url)
    expect(response.status()).toBe(401)
    expect(response.headers()["cache-control"]).toBe("no-store")
    expect(await response.json()).toMatchObject({ success: false, error: { code: "AUTH_REQUIRED" } })
  }
})

test("cross-origin login and arbitrary Go forwarding are rejected", async ({ request }) => {
  const response = await request.post(admin + "/api/auth/login", {
    headers: { Origin: cashier },
    data: { username: "example", password: "example" },
  })
  expect(response.status()).toBe(403)
  expect((await request.get(admin + "/api/admin/auth/me")).status()).toBe(404)
  expect((await request.post(display + "/api/display/state", { data: {} })).status()).toBe(405)
})
