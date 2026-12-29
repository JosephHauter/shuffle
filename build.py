"""Build with Python 3.9+, TypeScript 5.9, and Go 1.24+ on PATH."""
import base64, json, os, subprocess as sp, tempfile
from pathlib import Path
os.chdir(Path(__file__).resolve().parent)
web = Path('web')
def read(name): return (web/name).read_text(encoding='utf-8')
def b64(path): return base64.b64encode(path.read_bytes()).decode('ascii')
def inline(value): return json.dumps(value, ensure_ascii=True).replace('<',r'\u003c')
with tempfile.TemporaryDirectory() as tmp:
    js, wasm = Path(tmp)/'app.js', Path(tmp)/'engine.wasm'
    sp.run(['tsc','--strict','--noEmitOnError','--target','ES2022','--lib','ES2022,DOM,DOM.Iterable','--outFile',str(js),'web/app.ts'],check=True)
    root=Path(sp.check_output(['go','env','GOROOT'],text=True).strip())
    sp.run(['go','build','-buildvcs=false','-trimpath','-ldflags=-s -w','-o',str(wasm),'.'],env={**os.environ,'GOOS':'js','GOARCH':'wasm','CGO_ENABLED':'0'},check=True)
    worker=(root/'lib/wasm/wasm_exec.js').read_text()+'\n'+read('worker.js').replace('@@WASM@@',b64(wasm))
    styles=read('style.css')
    for font in ('body','mono'): styles=styles.replace('@@'+font+'@@',b64(web/'assets'/(font+'.woff2')))
    notices=Path('LICENSE').read_text()+'\nGo\n'+(root/'LICENSE').read_text()+'\nManrope\n'+read('assets/Manrope-LICENSE')+'\nIBM Plex Mono\n'+read('assets/Plex-LICENSE')
    out=read('index.html').replace('@@STYLE@@',styles).replace('@@LICENSES@@',inline(notices)).replace('@@EXAMPLES@@',inline([json.loads(p.read_text()) for p in sorted(Path('examples').glob('*.json'))])).replace('@@WORKER@@',worker).replace('@@APP@@',js.read_text(encoding='utf8'))
    assert '@@' not in out
    Path('dist').mkdir(exist_ok=True)
    Path('dist/Shuffle.html').write_text(out,encoding='utf8')
    print('Built dist/Shuffle.html')
