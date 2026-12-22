/**
 * Safely parses a fetch Response body as JSON.
 *
 * Returns the supplied fallback when the body is empty,
 * invalid JSON, or cannot be read.
 *
 * HTTP status handling remains the caller's responsibility.
 */
export async function safeJson<T>(response: Response, fallback: T): Promise<T> {
  try {
    const text = await response.text();

    if (!text.trim()) {
      return fallback;
    }

    return JSON.parse(text) as T;
  } catch {
    return fallback;
  }
}

/**
 * Safely parses a JSON response and ensures its value is an object.
 * Rejects null, arrays, strings, numbers, and booleans.
 */
export async function safeJsonObject<T extends object>(
  response: Response,
  fallback: T
): Promise<T> {
  const value = await safeJson<unknown>(response, fallback);

  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    return fallback;
  }

  return value as T;
}
