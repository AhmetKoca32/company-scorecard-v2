/** Geliştirme vekilinin hedefi: yerel API. Port, API'nin okuduğu `API_PORT` ayarıdır; boşsa API'nin varsayılanı. */
export function apiTarget(port?: string): string {
  return `http://localhost:${port || "8080"}`;
}
