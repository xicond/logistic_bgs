import { api } from './api'
import type { PingResponse } from '@/types/auth'

const baseURL = import.meta.env.VITE_API_BASE_URL || ''
export class SystemService {
  /**
   * Health probe checking the API gateway
   */
  async ping(signal?: AbortSignal): Promise<PingResponse> {
    const response = await api.get<PingResponse>('/api/probe', { signal })
    return response.data
  }

  async pingRest(externalSignal?: AbortSignal, timeoutMs: number = 2000): Promise<{
    ok: boolean,
    status: number,
    error?: string,
    totalMs: number,
  }> {
    const url = baseURL + '/probe'
    let controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), timeoutMs);

    const onExternalAbort = () => controller.abort();
    if (externalSignal) {
      if (externalSignal.aborted) {
        controller.abort();
      } else {
        externalSignal.addEventListener("abort", onExternalAbort, { once: true });
      }
    }

    // Cache-busting opsional jika proxy/CDN/browser nakal mengabaikan no-store
    const target = new URL(url, window.location.origin);
    target.searchParams.set("_t", `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`);

    const targetUrl = target.toString();
    const t0 = performance.now();
    try {
      const res = await fetch(targetUrl, {
        method: "HEAD",
        priority: "high",           // Prioritas fetch tinggi di browser yang mendukung Fetch Priority API
        cache: "no-store",          // Hindari HTTP cache browser (tanpa custom header agar tidak memicu CORS preflight OPTIONS)
        credentials: "same-origin", // Izinkan reuse koneksi HTTP/2 / keep-alive jika same-origin
        keepalive: false,           // Jangan campur dengan semantik keepalive request latar belakang
        mode: "cors",
        signal: controller.signal,
      });

      // const t1 = performance.now();
      // Konsumsi body agar stream selesai dibaca secara penuh
      await res.arrayBuffer();
      const t2 = performance.now();

      let totalMs = Number((t2 - t0).toFixed(2));
      if (typeof performance !== "undefined" && typeof performance.getEntriesByName === "function") {
        const entries = performance.getEntriesByName(targetUrl) as PerformanceResourceTiming[];
        const entry = entries[entries.length - 1];
        if (entry) {
          if (entry.requestStart > 0 && entry.responseEnd >= entry.requestStart) {
            totalMs = Number((entry.responseEnd - entry.requestStart).toFixed(2));
          } else if (entry.duration > 0) {
            totalMs = Number(entry.duration.toFixed(2));
          }
        }
      }

      return {
        ok: res.ok,
        status: res.status,
        totalMs
      };
    } catch (err: unknown) {
      const tErr = performance.now();
      const isAbort =
        (err instanceof DOMException || err instanceof Error) && err.name === "AbortError";
      const message =
        err instanceof Error || err instanceof DOMException ? err.message : String(err);

      if (externalSignal && externalSignal.aborted) {
        const error = Error("CanceledError")
        error.name = "CanceledError"
        throw error
      }
      console.log((tErr - t0).toFixed(2))
      return {
        ok: false,
        status: 0,
        error: isAbort ? "TIMEOUT" : message,
        totalMs: Number((tErr - t0).toFixed(2)),
      };
    } finally {
      clearTimeout(timer);
    }
  }
}

export const systemService = new SystemService()
