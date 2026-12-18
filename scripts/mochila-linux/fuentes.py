#!/usr/bin/env python3
"""Reúne el código fuente de lo que lleva la mochila de Linux.

    python3 scripts/mochila-linux/fuentes.py <carpeta de trabajo>

Lee de <carpeta de trabajo>/etapa qué versiones se instalaron y de
<carpeta de trabajo>/descargas las fuentes con las que construir.sh compiló
GCC y Git. Descarga el resto y deja tres ZIP en la carpeta de trabajo, cada
uno con un PROCEDENCIA.txt que lista archivo, huella y origen:

    Fuentes-Linux-<versión>-GCC-Git.zip   GCC, binutils, make, Git y lo que llevan enlazado; glibc y cabeceras del núcleo
    Fuentes-Linux-<versión>-R.zip         R y sus paquetes, en la versión instalada
    Fuentes-Linux-<versión>-Python.zip    CPython y sus paquetes, en la versión instalada

Quien publique la mochila debe publicar estos archivos a su lado: buena parte
de lo que contiene tiene licencia GPL o LGPL.
"""
import concurrent.futures
import glob
import hashlib
import json
import os
import re
import sys
import urllib.error
import urllib.request
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
AGENT = {"User-Agent": "mochila-linux-fuentes"}
ALMA = ["https://repo.almalinux.org/vault/8.10/BaseOS/Source/Packages/",
        "https://repo.almalinux.org/almalinux/8/BaseOS/Source/Packages/",
        "https://repo.almalinux.org/vault/8.10/AppStream/Source/Packages/"]


def env(path):
    out = {}
    for line in open(path, encoding="utf-8"):
        m = re.match(r"^([A-Z_0-9]+)=(.*)$", line.strip())
        if m:
            out[m.group(1)] = re.sub(r"\$\{?([A-Z_0-9]+)\}?", lambda v: out.get(v.group(1), ""), m.group(2).strip("\"'"))
    return out


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            h.update(block)
    return h.hexdigest()


def fetch(urls, dest, digest=None):
    """Descarga dest desde la primera dirección que responda. Devuelve la usada o None."""
    if os.path.exists(dest):
        return urls[0]
    for url in urls:
        try:
            with urllib.request.urlopen(urllib.request.Request(url, headers=AGENT), timeout=120) as r, open(dest + ".parcial", "wb") as out:
                for block in iter(lambda: r.read(1 << 20), b""):
                    out.write(block)
        except (urllib.error.URLError, OSError):
            continue
        if digest and sha256(dest + ".parcial") != digest:
            os.remove(dest + ".parcial")
            raise SystemExit("la huella no coincide: " + url)
        os.replace(dest + ".parcial", dest)
        return url
    return None


def fields(path, names):
    text = open(path, encoding="utf-8", errors="replace").read().split("\n\n")[0]
    return dict(re.findall(r"(?m)^(%s):\s*(.+)$" % "|".join(names), text))


def gather(jobs, folder):
    """jobs: (archivo, direcciones, huella). Devuelve (hechos, faltantes)."""
    os.makedirs(folder, exist_ok=True)
    done, missing = [], []
    with concurrent.futures.ThreadPoolExecutor(8) as pool:
        for (name, urls, digest), used in zip(jobs, pool.map(lambda j: fetch(j[1], os.path.join(folder, j[0]), j[2]), jobs)):
            (done if used else missing).append((name, used or urls[0]))
    return done, missing


def pack(target, folder, done, notes):
    lines = notes + ["", "Archivo | SHA-256 | Origen"]
    with zipfile.ZipFile(target, "w", zipfile.ZIP_STORED) as z:
        for name, url in sorted(done):
            path = os.path.join(folder, name)
            lines.append("%s | %s | %s" % (name, sha256(path), url))
            z.write(path, name)
        z.writestr("PROCEDENCIA.txt", "\n".join(lines) + "\n")
    print("%s: %d archivos, %.0f MiB" % (os.path.basename(target), len(done), os.path.getsize(target) / 2**20))


def main():
    work = os.path.abspath(sys.argv[1])
    v = env(os.path.join(HERE, "versiones.env"))
    stage, downloads, out = os.path.join(work, "etapa"), os.path.join(work, "descargas"), os.path.join(work, "fuentes")
    title = "Fuentes de la mochila %s para Linux x64" % v["MOCHILA_VERSION"]
    name = lambda part: os.path.join(work, "Fuentes-Linux-%s-%s.zip" % (v["MOCHILA_VERSION"], part))

    # GCC y Git: lo que compiló construir.sh, más los paquetes fuente del sysroot.
    folder = os.path.join(out, "gcc-git")
    os.makedirs(folder, exist_ok=True)
    done = []
    for key in ("GCC", "BINUTILS", "MAKE", "GIT", "ZLIB", "OPENSSL", "CURL"):
        file = os.path.basename(v[key + "_URL"])
        os.path.exists(os.path.join(folder, file)) or os.link(os.path.join(downloads, file), os.path.join(folder, file))
        done.append((file, v[key + "_URL"]))
    for path in sorted(glob.glob(os.path.join(downloads, "gcc-requisitos", "*.tar.*"))):
        file = os.path.basename(path)
        os.path.exists(os.path.join(folder, file)) or os.link(path, os.path.join(folder, file))
        done.append((file, "https://gcc.gnu.org/pub/gcc/infrastructure/" + file))
    packages = os.path.join(stage, "gcc", "licencias", "sysroot-paquetes.txt")
    srpms = sorted({line.split()[2] for line in open(packages, encoding="utf-8") if line.strip()})
    got, missing = gather([(s, [base + s for base in ALMA], None) for s in srpms], folder)
    if missing:
        raise SystemExit("no se encontraron los paquetes fuente: %s" % missing)
    pack(name("GCC-Git"), folder, done + got, [title, "", "GCC, binutils, make y Git se compilaron de estos archivos con los guiones de scripts/mochila-linux.",
         "GMP, MPFR, MPC, ISL y gettext van enlazados dentro de GCC; zlib, OpenSSL y curl, dentro de Git.",
         "Los .src.rpm son los paquetes fuente de AlmaLinux 8 de los que sale gcc/sysroot (glibc, libxcrypt y las cabeceras del núcleo)."])

    # R: el intérprete y cada paquete que no forma parte de él.
    folder = os.path.join(out, "r")
    src = v["R_REPO"].replace("__linux__/manylinux_2_28/", "") + "/src/contrib/"
    jobs = [("R-%s.tar.gz" % v["R_VERSION"], ["https://cran.r-project.org/src/base/R-%s/R-%s.tar.gz" % (v["R_VERSION"][0], v["R_VERSION"])], None)]
    for description in sorted(glob.glob(os.path.join(stage, "R", "lib", "R", "library", "*", "DESCRIPTION"))):
        f = fields(description, ["Package", "Version", "Priority"])
        if f.get("Priority") == "base":
            continue
        file = "%s_%s.tar.gz" % (f["Package"], f["Version"])
        jobs.append((file, [src + file, "https://cran.r-project.org/src/contrib/" + file,
                            "https://cran.r-project.org/src/contrib/Archive/%s/%s" % (f["Package"], file)], None))
    done, missing = gather(jobs, folder)
    notes = [title, "", "R %s (binario de Posit, https://cdn.posit.co/r/) y los paquetes instalados, en su versión exacta." % v["R_VERSION"],
             "Los paquetes base van dentro de las fuentes de R. Los binarios de Posit incluyen además bibliotecas",
             "de terceros (por ejemplo GDAL, GEOS y PROJ en sf) tal como Posit las compiló; sus avisos de licencia",
             "van en la carpeta de cada paquete."]
    if missing:
        notes += ["", "Sin fuentes en el repositorio: " + ", ".join(m[0] for m in missing)]
        print("R, sin fuentes:", [m[0] for m in missing])
    pack(name("R"), folder, done, notes)

    # Python: el intérprete y la distribución de fuentes de cada paquete.
    folder = os.path.join(out, "python")
    os.makedirs(folder, exist_ok=True)
    jobs = [("Python-%s.tar.xz" % v["PYTHON_VERSION"], ["https://www.python.org/ftp/python/%s/Python-%s.tar.xz" % (v["PYTHON_VERSION"], v["PYTHON_VERSION"])], None)]
    without = []
    for meta in sorted(glob.glob(os.path.join(stage, "python", "lib", "python3*", "site-packages", "*.dist-info", "METADATA"))):
        f = fields(meta, ["Name", "Version"])
        index = os.path.join(folder, ".%s-%s.json" % (f["Name"], f["Version"]))
        if not fetch(["https://pypi.org/pypi/%s/%s/json" % (f["Name"], f["Version"])], index):
            without.append("%s %s" % (f["Name"], f["Version"]))
            continue
        sdist = [u for u in json.load(open(index, encoding="utf-8"))["urls"] if u["packagetype"] == "sdist"]
        if not sdist:
            without.append("%s %s" % (f["Name"], f["Version"]))
            continue
        jobs.append((sdist[0]["filename"], [sdist[0]["url"]], sdist[0]["digests"]["sha256"]))
    done, missing = gather(jobs, folder)
    without += [m[0] for m in missing]
    notes = [title, "", "CPython %s (binario de python-build-standalone) y los paquetes instalados, en su versión exacta." % v["PYTHON_VERSION"],
             "Las ruedas de PyPI incluyen además bibliotecas de terceros tal como las compiló cada proyecto;",
             "sus avisos de licencia van en la carpeta .dist-info de cada paquete."]
    if without:
        notes += ["", "PyPI no ofrece distribución de fuentes de: " + ", ".join(without)]
        print("Python, sin distribución de fuentes:", without)
    pack(name("Python"), folder, done, notes)


if __name__ == "__main__":
    main()
