"""Check both browser strategies against the native solver's public JSON contract.
Compare WASM scratch results and native CLI output, including less common outcomes."""
from pathlib import Path
import json
import os
import subprocess
import tempfile
from playwright.sync_api import sync_playwright,expect
from stress import case,replay

with tempfile.TemporaryDirectory() as tmp, sync_playwright() as pw:
    exe=Path(tmp)/'shuffle'
    subprocess.run(['go','build','-buildvcs=false','-o',str(exe),'.'],check=True)
    browser=pw.chromium.launch(executable_path=os.getenv('BROWSER_BIN'))
    page=browser.new_page(offline=True, viewport={"width":1300,"height":940})
    page.set_default_timeout(15000)
    errors=[]
    page.on('pageerror',lambda e:errors.append(str(e)))
    page.goto(Path("dist/Shuffle.html").resolve().as_uri())
    expect(page.locator('#export')).to_be_enabled(timeout=15000)
    page.evaluate('document.fonts.ready')
    if os.getenv("SCREENSHOT"):
        page.screenshot(path=os.environ["SCREENSHOT"])
    cases=[json.loads(p.read_text()) for p in sorted(Path('examples').glob('*.json'))]
    cases.extend([case(10),case(170)])
    invalid_final=case(1)
    invalid_final['folders'][1]['to']='A'
    cases.append(invalid_final)
    cases.append(dict(drives=[dict(id='X',free=0)],folders=[]))
    cases.append(dict(drives=[dict(id='A',free=0),dict(id='B',free=0)],
        folders=[{'id':str(i),'size':i//2+1,'from':'AB'[i%2],'to':'BA'[i%2]} for i in range(40)]))
    for i,p in enumerate(cases):
        native=json.loads(subprocess.check_output([str(exe),'scratch','-'],input=json.dumps(p).encode()))
        if i<6:
            if i>0:page.select_option('#samples',str(i))
        else:
            page.evaluate('(p)=>{layout=p;sample.value="6";calculate()}',p)
        expect(page.locator('#export')).to_be_enabled(timeout=15000)
        result=page.evaluate('best')
        assert result==native, (i,result['status'],native['status'])
        status=result['status']
        if status in ('optimal','feasible'):
            replay(p,result)
            if status=='feasible':expect(page.locator('#status')).to_have_text('Feasible')
            if result['moves']:
                page.locator('.move').last.click()
                expect(page.locator('#summary')).to_contain_text('All folders')
        else:expect(page.locator('#status')).to_have_text('No fit' if status=='infeasible' else 'Unresolved')
        print(i,len(p['folders']),status,len(result['moves']))
    assert not errors,errors
    browser.close()
