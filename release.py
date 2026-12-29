"""Cross-compile optional, unsigned CLI packages. No downloads or publishing."""
import subprocess, zipfile, os, tempfile, hashlib
from pathlib import Path

os.chdir(Path(__file__).resolve().parent)
release=Path("release")
release.mkdir(exist_ok=True)
goroot=Path(subprocess.check_output(["go","env","GOROOT"],text=True).strip())
with tempfile.TemporaryDirectory() as temp:
    for target in ("linux-amd64","darwin-arm64","darwin-amd64","windows-amd64"):
        system,arch = target.split("-")
        exe="shuffle.exe" if system=="windows" else "shuffle"
        path=Path(temp)/exe
        subprocess.run(["go","build","-buildvcs=false","-trimpath","-ldflags=-s -w","-o",str(path),"."],
            env={**os.environ,"GOOS":system,"GOARCH":arch,"CGO_ENABLED":"0"},check=True)
        out=release/f"Shuffle-CLI-{target}.zip"
        with zipfile.ZipFile(out,"w",compression=zipfile.ZIP_DEFLATED) as archive:
            archive.write(path,exe)
            for f in ["LICENSE","docs/CLI.md",*Path('examples').glob('*.json')]:
                archive.write(f)
            archive.write(goroot/"LICENSE","GO-LICENSE")
        print(out,hashlib.sha256(out.read_bytes()).hexdigest(),flush=True)
