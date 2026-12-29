// Go runtime appended by build.py
const bytes = Uint8Array.from(atob("@@WASM@@"), (c) => c.charCodeAt(0));
const go = new Go();
const init = WebAssembly.instantiate(bytes, go.importObject).then(
  ({ instance }) => {
    go.run(instance).catch((e) => postMessage({ error: e.message }));
  },
);
onmessage = async ({ data }) => {
  try {
    await init;
    const result = JSON.parse(
      self.shuffleSolve(JSON.stringify(data.layout), data.mode),
    );
    postMessage(result);
  } catch (e) {
    postMessage({ error: String(e) });
  }
};
