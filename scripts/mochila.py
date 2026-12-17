"""Empaqueta el laboratorio Windows sin modificar las herramientas originales."""
import argparse
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile


def launchers(archive, root):
    # Los .exe de distlib guardan la ruta absoluta del Python que los creó.
    # Python puede abrirlos como aplicaciones ZIP desde su nueva ubicación.
    for script in sorted((root / "python" / "Scripts").iterdir()):
        if not script.is_file():
            continue
        with script.open("rb") as f:
            header = f.read(256 * 1024)
        if b"python.exe" not in header.lower() or b"#!" not in header:
            continue
        archive.writestr(f"runtime/python/{script.stem}.cmd",
                         f'@"%~dp0python.exe" "%~dp0Scripts\\{script.name}" %*\r\n')
    archive.writestr("runtime/python/pip.cmd", '@"%~dp0python.exe" -m pip %*\r\n')


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("runtime", type=Path)
    parser.add_argument("zip", type=Path)
    args = parser.parse_args()
    root = args.runtime.resolve(strict=True)
    if args.zip.resolve().is_relative_to(root):
        parser.error("Guarda el ZIP fuera del laboratorio.")
    for tool in ("python/python.exe", "R/bin/Rscript.exe", "go/bin/go.exe",
                 "git/cmd/git.exe", "w64devkit/bin/gcc.exe"):
        if not (root / tool).is_file():
            parser.error(f"Falta {tool}")
    with ZipFile(args.zip, "x", ZIP_DEFLATED, compresslevel=1) as archive:
        for path in sorted(root.rglob("*")):
            if path.is_symlink() or path.is_junction():
                raise ValueError(f"No se admiten enlaces: {path}")
            if path.is_file() or not any(path.iterdir()):
                archive.write(path, "runtime/" + path.relative_to(root).as_posix())
        launchers(archive, root)
