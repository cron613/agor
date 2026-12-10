// Headless sanity check for the WASM build, run under Node instead of a
// real browser (no GUI browser available in this environment). Not part
// of the shipped playground — just a one-off verification script.
import fs from "node:fs";
import "./wasm_exec.js";

const go = new globalThis.Go();
const wasmBuffer = fs.readFileSync(new URL("./agor.wasm", import.meta.url));
const { instance } = await WebAssembly.instantiate(wasmBuffer, go.importObject);
go.run(instance);

const src = `
func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

for i in range(10):
    print(fib(i))
`;
const out = globalThis.__agor_run(src);
console.log("---output---");
console.log(out);
if (out.trim().split("\n").join(",") !== "0,1,1,2,3,5,8,13,21,34") {
  console.error("MISMATCH");
  process.exit(1);
}
console.log("OK");
