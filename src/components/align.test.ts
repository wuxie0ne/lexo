import { expect, it } from "vitest";
import { letters, matches } from "./align";
it("marks a missing letter and adjacent swap", () => {
  expect(letters("confim", "confirm")[5]).toBe("repair");
  expect(letters("confrim", "confirm").slice(4, 6)).toEqual([
    "repair",
    "repair",
  ]);
  expect(letters("con", "confirm").slice(3)).toEqual(["", "", "", ""]);
});
it("retains words to the right and selects the second occurrence", () => {
  const m = matches(
    "I think that we should confirm that date",
    "we should confi",
    "m that date",
  );
  expect(m[2]).toBe("");
  expect(m[5][5]).toBe("repair");
  expect(m[7]).toBe("done");
});
