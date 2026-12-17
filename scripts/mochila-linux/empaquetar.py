"""Empaqueta la mochila de Linux x64 en un ZIP que RunExecAi sabe instalar.

Guarda los enlaces simbólicos y los permisos, que las herramientas de Linux
necesitan. No modifica la carpeta de origen.

    python3 empaquetar.py <carpeta con python, R, go, git y gcc> <salida.zip>
"""
import argparse
import datetime
import json
import os
import re
import stat
import sys
import time
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZIP_STORED, ZipFile, ZipInfo

TOOLS = ("python/bin/python3", "R/bin/Rscript", "go/bin/go", "git/bin/git", "gcc/bin/gcc")
# Un guion de Python que encuentra a su intérprete junto a él, esté donde esté.
SHEBANG = b"#!/bin/sh\n'''exec' \"$(dirname -- \"$(readlink -f -- \"$0\")\")/python3\" \"$0\" \"$@\"\n' '''\n"
STORED = {".gz", ".xz", ".bz2", ".zst", ".zip", ".png", ".jpg", ".jpeg", ".rds", ".rdb", ".rdx", ".whl"}


def versions(env_file):
    out = {}
    for line in env_file.read_text(encoding="utf-8").splitlines():
        if "=" in line and not line.startswith("#"):
            key, value = line.split("=", 1)
            out[key] = value
    return out


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("etapa", type=Path)
    parser.add_argument("zip", type=Path)
    parser.add_argument("--nivel", type=int, default=6, help="compresión de 1 a 9")
    args = parser.parse_args()
    root = args.etapa.resolve(strict=True)
    if args.zip.resolve().is_relative_to(root):
        parser.error("Guarda el ZIP fuera de la carpeta de origen.")
    for tool in TOOLS:
        if not (root / tool).exists():
            parser.error(f"Falta {tool}")
    v = versions(Path(__file__).with_name("versiones.env"))

    py_packages = len(list((root / "python/lib").glob("python3*/site-packages/*.dist-info")))
    r_packages = sum(1 for p in (root / "R/lib/R/library").iterdir() if (p / "DESCRIPTION").is_file())
    meta = {
        "laboratorio": {
            "nombre": "Laboratorio Portable de Vibe Coding",
            "version": v["MOCHILA_VERSION"],
            "fecha": datetime.date.today().isoformat(),
            "sistema": "linux-x64",
            "glibc_minima": "2.28",
        },
        "componentes": {
            "python": v["PYTHON_VERSION"], "R": v["R_VERSION"], "go": v["GO_VERSION"], "git": v["GIT_VERSION"],
            "gcc": v["GCC_VERSION"], "binutils": v["BINUTILS_VERSION"], "make": v["MAKE_VERSION"],
            "python_paquetes": py_packages, "R_paquetes": r_packages,
        },
    }
    sources = "".join(f"{name}: {v[name + '_URL']}\n" for name in ("PYTHON", "R", "GO", "GIT", "ZLIB", "OPENSSL", "CURL", "GCC", "BINUTILS", "MAKE"))
    notice = (
        f"Mochila {v['MOCHILA_VERSION']} para Linux x64 (glibc 2.28 o posterior)\n\n"
        "Python, R y Go son las compilaciones portables de sus proyectos, sin modificar.\n"
        "GCC, binutils, make y Git se compilaron de sus fuentes originales con los guiones de\n"
        "scripts/mochila-linux de https://github.com/abxda/runexecai. La carpeta gcc/sysroot\n"
        "contiene las cabeceras y bibliotecas de glibc y del núcleo de la imagen base.\n"
        "GMP, MPFR, MPC e ISL van enlazados dentro de GCC; curl, OpenSSL y zlib, dentro de Git.\n"
        f"Los paquetes de R vienen de {v['R_REPO']}\n"
        "y los de Python, de PyPI; cada uno conserva su licencia en su carpeta.\n\n"
        "Fuentes y binarios de origen:\n" + sources
    )

    seen_inodes = {}
    count = links = 0
    started = time.time()
    with ZipFile(args.zip, "x", ZIP_DEFLATED, compresslevel=args.nivel) as archive:
        def add_bytes(name, data, mode=0o644):
            info = ZipInfo("runtime/" + name, time.localtime()[:6])
            info.create_system = 3
            info.external_attr = (stat.S_IFREG | mode) << 16
            info.compress_type = ZIP_DEFLATED
            archive.writestr(info, data)

        def add_link(name, target, mtime):
            info = ZipInfo("runtime/" + name, time.localtime(max(mtime, 315619200))[:6])
            info.create_system = 3
            info.external_attr = (stat.S_IFLNK | 0o777) << 16
            info.compress_type = ZIP_STORED
            archive.writestr(info, target)

        add_bytes("version.json", json.dumps(meta, ensure_ascii=False, indent=2))
        add_bytes("avisos-licencias/LEEME.txt", notice)
        info = ZipInfo("runtime/go_workspace/")
        info.create_system = 3
        info.external_attr = (stat.S_IFDIR | 0o755) << 16 | 0x10
        archive.writestr(info, b"")

        # Solo las cinco herramientas: la carpeta puede tener restos de la construcción.
        walks = (step for top in sorted({t.split("/")[0] for t in TOOLS}) for step in os.walk(root / top))
        for dirpath, dirnames, filenames in walks:
            dirnames[:] = sorted(d for d in dirnames if d != "__pycache__")
            here = Path(dirpath)
            if not dirnames and not filenames:
                # Una carpeta vacía también cuenta: hay enlaces que apuntan a ella.
                info = ZipInfo("runtime/" + here.relative_to(root).as_posix() + "/")
                info.create_system = 3
                info.external_attr = (stat.S_IFDIR | 0o755) << 16 | 0x10
                archive.writestr(info, b"")
                continue
            # Un enlace a carpeta aparece entre las carpetas; se guarda como enlace.
            for name in list(dirnames):
                if (here / name).is_symlink():
                    dirnames.remove(name)
                    filenames.append(name)
            for name in sorted(filenames):
                path = here / name
                rel = path.relative_to(root).as_posix()
                st = path.lstat()
                if rel.startswith(("gcc/licencias/", "git/licencias/")):
                    rel = "avisos-licencias/" + rel.split("/", 2)[2]
                if stat.S_ISLNK(st.st_mode):
                    target = os.readlink(path)
                    if os.path.isabs(target):
                        raise ValueError(f"Enlace con ruta absoluta: {rel} -> {target}")
                    if not path.resolve().is_relative_to(root):
                        raise ValueError(f"Enlace que sale de la mochila: {rel} -> {target}")
                    add_link(rel, target, st.st_mtime)
                    links += 1
                    continue
                if not stat.S_ISREG(st.st_mode):
                    raise ValueError(f"No se admite este tipo de archivo: {rel}")
                if path.suffix in {".pyc", ".pyo"} or name == "direct_url.json":
                    continue
                # Los enlaces duros (gcc y x86_64-pc-linux-gnu-gcc son el mismo
                # archivo) se guardan una vez; los demás nombres apuntan al primero.
                if st.st_nlink > 1:
                    first = seen_inodes.setdefault((st.st_dev, st.st_ino), rel)
                    if first != rel and not rel.startswith("avisos-licencias/"):
                        add_link(rel, os.path.relpath(first, os.path.dirname(rel)), st.st_mtime)
                        links += 1
                        continue
                mode = 0o755 if st.st_mode & 0o111 else 0o644
                if rel.startswith("python/bin/"):
                    with path.open("rb") as f:
                        first_line = f.readline(512)
                    if first_line.startswith(b"#!") and b"python" in first_line and not first_line.startswith(b"#!/bin/sh"):
                        add_bytes(rel, SHEBANG + path.read_bytes().split(b"\n", 1)[1], 0o755)
                        count += 1
                        continue
                info = ZipInfo("runtime/" + rel, time.localtime(max(st.st_mtime, 315619200))[:6])
                info.create_system = 3
                info.external_attr = (stat.S_IFREG | mode) << 16
                info.compress_type = ZIP_STORED if path.suffix.lower() in STORED else ZIP_DEFLATED
                with path.open("rb") as src, archive.open(info, "w", force_zip64=st.st_size >= 1 << 31) as dest:
                    while chunk := src.read(1 << 20):
                        dest.write(chunk)
                count += 1
    with ZipFile(args.zip) as z:
        names = z.namelist()
        if len(set(names)) != len(names):
            raise ValueError("El ZIP contiene rutas duplicadas.")
        leaked = [n for n in names if re.search(r"(^|/)\.\.(/|$)", n) or not n.startswith("runtime/")]
        if leaked:
            raise ValueError(f"Rutas no válidas: {leaked[:3]}")
    size = args.zip.stat().st_size
    print(f"{count} archivos y {links} enlaces, {size / 1e9:.2f} GB, {time.time() - started:.0f} s")
    print(json.dumps(meta["componentes"], ensure_ascii=False))


if __name__ == "__main__":
    sys.exit(main())
