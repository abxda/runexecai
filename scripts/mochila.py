"""Empaqueta el laboratorio Windows sin modificar las herramientas originales."""
import argparse
import io
import json
import re
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile


def add_script(archive, script):
    data = script.read_bytes()
    if not re.search(rb'#![^\r\n]{0,512}python\.exe"?\r?\n', data[:256 * 1024], re.I):
        return False
    # Los lanzadores de distlib contienen el intérprete absoluto y un ZIP.
    if script.suffix.lower() == ".exe":
        with ZipFile(io.BytesIO(data)) as launcher:
            data = launcher.read("__main__.py")
    elif data.startswith(b"#!"):
        data = data.split(b"\n", 1)[1]
    name = script.stem + ".py"
    archive.writestr("runtime/python/Scripts/" + name, data)
    archive.writestr(f"runtime/python/{script.stem}.cmd",
                     f'@"%~dp0python.exe" "%~dp0Scripts\\{name}" %*\r\n')
    return True


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("runtime", type=Path)
    parser.add_argument("zip", type=Path)
    parser.add_argument("--avisos", type=Path, help="carpeta con avisos de licencia adicionales")
    args = parser.parse_args()
    root = args.runtime.resolve(strict=True)
    if args.zip.resolve().is_relative_to(root):
        parser.error("Guarda el ZIP fuera del laboratorio.")
    for tool in ("python/python.exe", "R/bin/Rscript.exe", "go/bin/go.exe",
                 "git/cmd/git.exe", "w64devkit/bin/gcc.exe"):
        if not (root / tool).is_file():
            parser.error(f"Falta {tool}")
    with ZipFile(args.zip, "x", ZIP_DEFLATED, compresslevel=1) as archive:
        archive.writestr("runtime/visual-cpp-x64.txt",
                         "Microsoft Visual C++ v14 x64: https://aka.ms/vc14/vc_redist.x64.exe\r\n")
        archive.writestr("runtime/python/pip.cmd", '@"%~dp0python.exe" -m pip %*\r\n')
        if args.avisos:
            for path in sorted(args.avisos.rglob("*")):
                if path.is_file():
                    archive.write(path, "runtime/avisos-licencias/" + path.relative_to(args.avisos).as_posix())
        for path in sorted(root.rglob("*")):
            if path.is_symlink() or path.is_junction():
                raise ValueError(f"No se admiten enlaces: {path}")
            rel = path.relative_to(root).as_posix()
            if "__pycache__" in path.parts or path.suffix.lower() in {".pyc", ".pdb"} or path.name == "direct_url.json":
                continue
            if re.fullmatch(r"(msvcp|vcruntime|vcomp|concrt|vccorlib|msvcr)\d+[\w-]*\.dll", path.name, re.I):
                continue
            # Su licencia prohíbe redistribuirlas. Git solo las usa para el inicio de sesión integrado de Windows.
            if re.fullmatch(r"msalruntime\w*\.dll|Microsoft\.Identity\.Client\.NativeInterop\.dll", path.name, re.I):
                continue
            if rel == "version.json":
                version = json.loads(path.read_text(encoding="utf-8-sig"))
                archive.writestr("runtime/version.json", json.dumps(
                    {k: version[k] for k in ("laboratorio", "componentes")}, ensure_ascii=False, indent=2))
            elif path.parent == root / "python" / "Scripts" and path.is_file() and add_script(archive, path):
                continue
            elif path.is_file() or not any(path.iterdir()):
                archive.write(path, "runtime/" + rel)
