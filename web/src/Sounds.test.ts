import { expect, it } from "vitest";
import { isCustom } from "./Sounds";

it("treats sounds in custom/ or without a description as custom", () => {
  expect(isCustom({ id: "beep", text: "(a beep)" })).toBe(false);
  expect(isCustom({ id: "welcome" })).toBe(true);
  expect(isCustom({ id: "custom/welcome", text: "Welcome" })).toBe(true);
});
