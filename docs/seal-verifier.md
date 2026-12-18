# Seal verifier page

The page in `verifier/` checks a sealed video bundle in the browser. Given a video URL it finds the bundle,
checks every part with WebCrypto and the Go standard library compiled to WebAssembly, and shows each check with
its raw values. It sends nothing to a server of ours and renders fetched text only through `textContent`.

## What it checks

1. **Discovery**, in this order: `x-amz-meta-evidence-*` headers of a HEAD request, a sibling `manifest.json`, the
   sidecar `VIDEO.evidence.json`, then URLs given by hand (`manifest`, `signature`, `timestamp`, `pubkey`,
   `chunks`). A bundle-folder URL is also accepted. The method that worked is shown.
2. **Manifest**, **signature** (Ed25519 over `evidencelock-v1\n` plus the manifest bytes), **signer** (public key
   and fingerprint), **chunks** (Merkle root over `chunks.bin`), **timestamp** (RFC 3161 imprint over the
   signature), **video** (every chunk, then the whole-file SHA-256).
3. The video is read with Range requests into one reused buffer, so a 1 GiB file is never held in memory.

## What it does not prove

- A bundle that is self-consistent but re-signed with another key passes unless an expected fingerprint is given.
  A fingerprint taken from the share link proves nothing; the page says so.
- The timestamp authority's certificate chain and CMS signature are not validated. The page shows the imprint
  result and the `openssl ts -verify` commands to run.
- The `<video>` player fetches the file by itself; it does not play the verified bytes.
- A chunk size above 32 MiB is refused.

## Query parameters

`v` (video URL), `manifest`, `signature`, `timestamp`, `pubkey`, `chunks`, `fp` (expected fingerprint, hex),
`crypto=stdlib` (skip WebCrypto).

## Hosting

The output is static: `index.html`, `main.wasm`, `wasm_exec.js`, `loader.js`, `fetch.js` and `verifier.css`.
The storage that holds the bundles MUST answer cross-origin reads:

- `Access-Control-Allow-Origin` for the page's origin (or `*`);
- `Access-Control-Expose-Headers` listing `Content-Length`, `Content-Range`, `Accept-Ranges` and the six
  `x-amz-meta-evidence-*` headers;
- `Range` requests with `206` and `Content-Range`.

Without the exposed headers the page falls back to the sibling and the sidecar.

## Tests

`go test ./verifier` builds fixtures with the seal CLI through `.claude/skills/seal-fixtures`. Set `SEAL_SRC` to a
seal checkout; ffmpeg and python3 MUST be installed, otherwise the tests skip (set `SEAL_FIXTURES_REQUIRED=1` to
fail instead). `-short` skips the 1 GiB case.
