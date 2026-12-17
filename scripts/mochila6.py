"""Build the Windows 6.0 backpack from the reviewed 5.0 archive and CPython build."""
import argparse
import hashlib
import json
import shutil
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED, ZipInfo

BASE = "c5aa53efce4564d6f6a8e8955af64aeb4816aba0160ce27b1794e964c29ab980"
NOTICE = """Mochila 6.0 para Windows x64

Incluye una compilación modificada de CPython 3.13.15 de 64 bits.
El generador de bytes aleatorios usa ProcessPrng de Windows.
La modificación solo afecta al arranque y a la obtención de bytes aleatorios.
El aislamiento depende del motor y de la comprobación en RunExecAi.
La mochila por sí sola no limita los permisos ni el acceso a internet.

Fuentes de CPython: https://github.com/python/cpython/tree/4061bc4c35f7c26f25264666d4ba083b93d2f6f9
Modificación: scripts/build_python.py de abxda/runexecai, revisión 48d138c.
Copyright y condiciones en LICENSE-CPython.txt.
"""


def build(base, adapter, output):
    with base.open("rb") as f:
        if hashlib.file_digest(f, "sha256").hexdigest() != BASE:
            raise ValueError("Se requiere la mochila 5.0 sin VC original.")
    replacements = {"runtime/python/" + name: (adapter / "PCbuild/amd64" / name).read_bytes()
                    for name in ("python.exe", "python313.dll")}
    with ZipFile(base) as old, ZipFile(output, "x", ZIP_DEFLATED, compresslevel=1) as new:
        meta = json.loads(old.read("runtime/version.json"))
        meta["laboratorio"].update(version="6.0", fecha="2026-12-17", linaje="Mochila 5.0 sin VC")
        meta["componentes"]["python_generador"] = "Windows ProcessPrng"
        replacements["runtime/version.json"] = json.dumps(meta, ensure_ascii=False, indent=2).encode()
        for entry in old.infolist():
            if entry.filename in replacements:
                new.writestr(entry.filename, replacements.pop(entry.filename))
            else:
                info = ZipInfo(entry.filename, entry.date_time)
                info.external_attr = entry.external_attr
                info.compress_type = ZIP_DEFLATED
                with old.open(entry) as src, new.open(info, "w") as dest:
                    shutil.copyfileobj(src, dest, 1024 * 1024)
        if replacements:
            raise ValueError("La mochila de origen no contiene los archivos esperados.")
        new.write(adapter / "LICENSE", "runtime/python/LICENSE-CPython.txt")
        new.writestr("runtime/python/CAMBIOS-6.0.txt", NOTICE)
    with ZipFile(output) as z:
        bad = z.testzip()
        if bad or len(set(z.namelist())) != len(z.filelist):
            raise ValueError("El ZIP contiene errores o rutas duplicadas.")
        print(len(z.filelist), "entradas verificadas")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("base", "adapter", "output"):
        parser.add_argument(name, type=Path)
    args = parser.parse_args()
    build(args.base, args.adapter, args.output)
