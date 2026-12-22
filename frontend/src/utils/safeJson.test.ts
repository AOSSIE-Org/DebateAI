import { describe, expect, it, vi } from "vitest";
import { safeJson, safeJsonObject } from "./safeJson";

function createResponse(body: string, status = 200): Response {
  return {
    status,
    ok: status >= 200 && status < 300,
    text: async () => body,
  } as Response;
}

describe("safeJson", () => {
  it("parses a valid JSON response", async () => {
    const response = createResponse('{"message":"Success"}');

    await expect(safeJson(response, {})).resolves.toEqual({
      message: "Success",
    });
  });

  it("returns fallback for an empty response", async () => {
    const response = createResponse("", 200);

    await expect(safeJson(response, {})).resolves.toEqual({});
  });

  it("returns fallback for malformed JSON", async () => {
    const response = createResponse("{invalid json");

    await expect(safeJson(response, {})).resolves.toEqual({});
  });

  it("returns fallback for an HTML response", async () => {
    const response = createResponse("<html>Server error</html>", 500);

    await expect(safeJson(response, {})).resolves.toEqual({});
  });

  it("preserves valid JSON from an HTTP error response", async () => {
    const response = createResponse('{"error":"Invalid credentials"}', 401);

    await expect(safeJson(response, {})).resolves.toEqual({
      error: "Invalid credentials",
    });
  });

  it("returns fallback when reading the response fails", async () => {
    const response = {
      text: async () => {
        throw new Error("Failed to read response");
      },
    } as unknown as Response;
    await expect(safeJson(response, {})).resolves.toEqual({});
  });

  it("reads a response body only once", async () => {
    const text = vi.fn(async () => '{"message":"Success"}');
    const response = { text } as unknown as Response;

    await expect(safeJsonObject(response, {})).resolves.toEqual({
      message: "Success",
    });
    expect(text).toHaveBeenCalledTimes(1);
  });
});
describe("safeJsonObject", () => {
  it("parses a valid JSON object", async () => {
    const response = createResponse('{"message":"Success"}');

    await expect(safeJsonObject(response, {})).resolves.toEqual({
      message: "Success",
    });
  });

  it("returns fallback for JSON null", async () => {
    const response = createResponse("null");

    await expect(safeJsonObject(response, {})).resolves.toEqual({});
  });

  it("returns fallback for a JSON array", async () => {
    const response = createResponse("[1, 2, 3]");

    await expect(safeJsonObject(response, {})).resolves.toEqual({});
  });

  it("returns fallback for a JSON string", async () => {
    const response = createResponse('"Server error"');

    await expect(safeJsonObject(response, {})).resolves.toEqual({});
  });

  it("returns fallback for a JSON number", async () => {
    const response = createResponse("500");

    await expect(safeJsonObject(response, {})).resolves.toEqual({});
  });

  it("returns fallback for a JSON boolean", async () => {
    const response = createResponse("false");

    await expect(safeJsonObject(response, {})).resolves.toEqual({});
  });
});
