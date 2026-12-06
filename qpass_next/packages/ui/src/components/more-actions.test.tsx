import { cleanup, fireEvent, render, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import { MoreActionItem, MoreActions } from "./more-actions"

afterEach(() => {
  cleanup()
})

describe("MoreActions", () => {
  it("renders a fixed z-50 popover menu and closes on item selection", () => {
    const onEdit = vi.fn()
    render(
      <MoreActions>
        <MoreActionItem onSelect={onEdit}>Edit</MoreActionItem>
      </MoreActions>,
    )

    const trigger = screen.getByRole("button", { name: "More actions" })
    fireEvent.click(trigger)

    const menu = screen.getByRole("group", { name: "More actions" })
    expect(menu.className).toContain("fixed")
    expect(menu.className).toContain("z-50")
    expect(trigger).toHaveAttribute("aria-expanded", "true")

    fireEvent.click(screen.getByRole("button", { name: "Edit" }))
    expect(onEdit).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole("group", { name: "More actions" })).not.toBeInTheDocument()
  })

  it("closes on Escape and restores focus to the trigger", () => {
    render(
      <MoreActions>
        <MoreActionItem onSelect={() => undefined}>Assign operator</MoreActionItem>
      </MoreActions>,
    )

    const trigger = screen.getByRole("button", { name: "More actions" })
    fireEvent.click(trigger)
    expect(screen.getByRole("group", { name: "More actions" })).toBeInTheDocument()

    fireEvent.keyDown(document, { key: "Escape" })
    expect(screen.queryByRole("group", { name: "More actions" })).not.toBeInTheDocument()
    expect(trigger).toHaveFocus()
  })
})
