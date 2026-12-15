export async function api(path, method = "GET", body) {
  const response = await fetch(`/api${path}`, {
    method,
    ...(method === "GET" ? {} : { headers: { "Content-Type": "application/json" }, body: JSON.stringify(body ?? {}) })
  });
  const payload = await response.json();
  if (!response.ok) throw Object.assign(new Error(payload.error || "Something went wrong."), { status: response.status });
  return payload;
}
