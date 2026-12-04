import { render, screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"
import { Button } from "./button"

describe("Button", () => {
  it("shows an accessible loading state and blocks repeat activation", () => {
    render(<Button loading>Save changes</Button>)

    const button = screen.getByRole("button", { name: "Save changes" })
    expect(button).toBeDisabled()
    expect(button).toHaveAttribute("aria-busy", "true")
  })
})
