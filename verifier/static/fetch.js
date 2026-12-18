"use strict";
// Read-only fetch helpers for the verifier. Nothing is ever sent to a server of ours.
(() => {
  const base = (signal) => ({ mode: "cors", credentials: "omit", cache: "no-store", referrerPolicy: "no-referrer", signal });

  function fail(name, message) {
    const e = new Error(message);
    e.name = name;
    throw e;
  }

  function checkStatus(resp) {
    if (resp.status === 404) fail("NotFound", "HTTP 404");
    if (!resp.ok) fail("HTTP", "HTTP " + resp.status);
  }

  async function readLimited(resp, limit) {
    const declared = Number(resp.headers.get("content-length"));
    if (declared > limit) {
      resp.body && resp.body.cancel();
      fail("TooLarge", "response larger than " + limit + " bytes");
    }
    const reader = resp.body.getReader();
    const parts = [];
    let total = 0;
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      total += value.length;
      if (total > limit) {
        reader.cancel();
        fail("TooLarge", "response larger than " + limit + " bytes");
      }
      parts.push(value);
    }
    const out = new Uint8Array(total);
    let at = 0;
    for (const p of parts) {
      out.set(p, at);
      at += p.length;
    }
    return out;
  }

  let pooled = null;

  async function readInto(resp, size) {
    let reader;
    try {
      reader = resp.body.getReader({ mode: "byob" });
    } catch (_) {
      return readLimited(resp, size);
    }
    let buffer = pooled && pooled.byteLength >= size ? pooled : new ArrayBuffer(size);
    pooled = null;
    let total = 0;
    while (total < size) {
      const { done, value } = await reader.read(new Uint8Array(buffer, total, size - total));
      if (value) {
        buffer = value.buffer;
        total += value.byteLength;
      }
      if (done) break;
    }
    if (total === size) {
      const extra = await reader.read(new Uint8Array(new ArrayBuffer(1)));
      if (!extra.done) {
        reader.cancel();
        fail("TooLarge", "response larger than " + size + " bytes");
      }
    }
    pooled = buffer;
    return new Uint8Array(buffer, 0, total);
  }

  window.sealFetch = {
    async head(url, signal) {
      const resp = await fetch(url, { ...base(signal), method: "HEAD" });
      checkStatus(resp);
      const headers = {};
      resp.headers.forEach((v, k) => { headers[k.toLowerCase()] = v; });
      return { headers };
    },
    async get(url, limit, signal) {
      const resp = await fetch(url, { ...base(signal), method: "GET" });
      checkStatus(resp);
      return readLimited(resp, limit);
    },
    async range(url, start, end, signal) {
      const resp = await fetch(url, { ...base(signal), method: "GET", headers: { Range: "bytes=" + start + "-" + end } });
      if (resp.status === 200) {
        resp.body && resp.body.cancel();
        fail("RangeIgnored", "the server ignored the Range header");
      }
      if (resp.status !== 206) checkStatus(resp);
      const m = /^bytes (\d+)-(\d+)\/(\d+)$/.exec(resp.headers.get("content-range") || "");
      if (!m || Number(m[1]) !== start) fail("BadRange", "missing or wrong Content-Range");
      const data = await readInto(resp, end - start + 1);
      return { data, total: Number(m[3]) };
    },
  };
})();
