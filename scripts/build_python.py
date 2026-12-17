# Build the Windows adapter from pinned CPython sources. Never patch an installed Python.
from pathlib import Path
import sys

source = Path(sys.argv[1]) / 'Python' / 'bootstrap_hash.c'
text = source.read_text(encoding='utf8')
start = text.index('    while (size > 0)', text.index('win32_urandom('))
end = text.index('    return 0;', start)
if 'BCryptGenRandom(NULL, buffer, chunk' not in text[start:end]:
    raise SystemExit('Unexpected CPython source')
text = text[:start] + '''    if (size <= 0) {
        return 0;
    }
    typedef BOOL (WINAPI *ProcessPrngFn)(PBYTE, SIZE_T);
    HMODULE module = LoadLibraryExW(L"bcryptprimitives.dll", NULL,
                                    LOAD_LIBRARY_SEARCH_SYSTEM32);
    ProcessPrngFn generate = module ?
        (ProcessPrngFn)(void *)GetProcAddress(module, "ProcessPrng") : NULL;
    BOOL ok = generate && generate(buffer, (SIZE_T)size);
    if (module) {
        FreeLibrary(module);
    }
    if (!ok) {
        if (raise) {
            PyErr_SetString(PyExc_OSError, "Windows ProcessPrng unavailable");
        }
        return -1;
    }
''' + text[end:]
source.write_text(text, encoding='utf8')
