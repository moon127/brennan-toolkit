#!/usr/bin/env python3
"""Print a Windows program's subsystem: "gui" (2) or "console" (3).

Used by CI to check that "Brennan Toolkit.exe" is a GUI program and brennan.exe a
console program (D20). Usage: pe-subsystem.py FILE
"""
import struct
import sys


def subsystem(path):
    with open(path, "rb") as f:
        data = f.read(4096)
    if data[:2] != b"MZ":
        raise ValueError("not a Windows program (no MZ header)")
    pe = struct.unpack_from("<I", data, 0x3C)[0]
    if data[pe:pe + 4] != b"PE\0\0":
        raise ValueError("no PE header")
    # PE signature (4) + COFF header (20), then the optional header: Magic first,
    # and Subsystem at offset 68 in both PE32 (0x10b) and PE32+ (0x20b).
    opt = pe + 24
    if struct.unpack_from("<H", data, opt)[0] not in (0x10B, 0x20B):
        raise ValueError("unknown optional header")
    value = struct.unpack_from("<H", data, opt + 68)[0]
    return {2: "gui", 3: "console"}.get(value, "other(%d)" % value)


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: pe-subsystem.py FILE")
    try:
        # No newline: Git Bash on Windows would keep the \r of a \r\n in $(...).
        sys.stdout.write(subsystem(sys.argv[1]))
    except (OSError, ValueError, struct.error) as e:
        sys.exit("pe-subsystem: %s: %s" % (sys.argv[1], e))
