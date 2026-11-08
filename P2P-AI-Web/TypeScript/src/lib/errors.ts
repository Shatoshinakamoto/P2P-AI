// Typed API error mapped to a JSON response by the http helpers (no stack traces leak - CWE-209).
export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public code: string = "error",
    public headers: Record<string, string> = {},
  ) {
    super(message);
  }
}
