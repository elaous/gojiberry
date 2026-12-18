"use strict";
const go = new Go();
WebAssembly.instantiateStreaming(fetch("main.wasm"), go.importObject).then((result) => {
  window.__wasmMemory = result.instance.exports.mem;
  go.run(result.instance);
}).catch((err) => {
  const state = document.getElementById("state");
  state.textContent = JSON.stringify({ phase: "error", error: String(err) });
});
