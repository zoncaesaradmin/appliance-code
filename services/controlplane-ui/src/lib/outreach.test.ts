import { describe, expect, it } from "vitest";
import { parseOutreachPhones } from "./outreach";

describe("parseOutreachPhones", () => {
  it("accepts comma- and newline-separated digits-only international numbers", () => {
    expect(parseOutreachPhones("919008098363,\n 919876543210")).toEqual({
      phones: ["919008098363", "919876543210"],
      invalid: [],
      duplicates: []
    });
  });

  it("rejects plus signs and punctuation while preserving valid entries", () => {
    expect(parseOutreachPhones("+919008098363,919008098363x,919876543210")).toEqual({
      phones: ["919876543210"],
      invalid: ["+919008098363", "919008098363x"],
      duplicates: []
    });
  });

  it("removes duplicate recipients from a batch", () => {
    expect(parseOutreachPhones("919008098363,919008098363")).toEqual({
      phones: ["919008098363"],
      invalid: [],
      duplicates: ["919008098363"]
    });
  });
});
