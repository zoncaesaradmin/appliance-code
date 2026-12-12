import { describe, expect, it } from "vitest";
import { ApiError } from "../platform/api/transport";
import { isOutreachRejection, parseOutreachPhones } from "./outreach";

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

describe("isOutreachRejection", () => {
  it("distinguishes rejection before submission from an uncertain response", () => {
    expect(isOutreachRejection(new ApiError(400, "channel is unavailable\n"))).toBe(true);
    expect(isOutreachRejection(new ApiError(502, "outreach preparation is unavailable"))).toBe(true);
    expect(isOutreachRejection(new ApiError(503, "outreach is unavailable"))).toBe(true);
    expect(isOutreachRejection(new ApiError(502, "outreach delivery failed"))).toBe(false);
    expect(isOutreachRejection(new ApiError(503, "A response could not be confirmed"))).toBe(false);
    expect(isOutreachRejection(new ApiError(0, "Connection lost"))).toBe(false);
  });
});
