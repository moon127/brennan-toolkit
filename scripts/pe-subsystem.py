#!/usr/bin/env python3
"""Print a Windows program's subsystem: "gui" (2) or "console" (3); with
--icon, "yes" if it has an icon (D51), else "no".

Used by CI to check that "Brennan Toolkit.exe" is a GUI program and brennan.exe a
console program (D20). Usage: pe-subsystem.py [--icon] FILE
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


RT_GROUP_ICON = 14


def has_icon(path):
    """Whether the program has an icon (D51): an icon group among the types
    at the top of its resource table."""
    with open(path, "rb") as f:
        data = f.read()
    if data[:2] != b"MZ":
        raise ValueError("not a Windows program (no MZ header)")
    pe = struct.unpack_from("<I", data, 0x3C)[0]
    sections, opt_size = struct.unpack_from("<H12xH", data, pe + 6)
    opt = pe + 24
    # The data directories start at 96 (PE32) or 112 (PE32+); resources are
    # the third, 8 bytes each (address, size).
    start = {0x10B: 96, 0x20B: 112}[struct.unpack_from("<H", data, opt)[0]]
    rva, size = struct.unpack_from("<II", data, opt + start + 2 * 8)
    if size == 0:
        return False
    # Find the file offset of that address through the section table.
    table = opt + opt_size
    for i in range(sections):
        vsize, vaddr, _, raw = struct.unpack_from("<IIII", data, table + i * 40 + 8)
        if vaddr <= rva < vaddr + max(vsize, 1):
            root = raw + rva - vaddr
            break
    else:
        raise ValueError("resource table outside every section")
    named, ids = struct.unpack_from("<HH", data, root + 12)
    for e in range(named, named + ids):
        if struct.unpack_from("<I", data, root + 16 + e * 8)[0] == RT_GROUP_ICON:
            return True
    return False


if __name__ == "__main__":
    args = sys.argv[1:]
    resources = args[:1] == ["--icon"]
    if resources:
        args = args[1:]
    if len(args) != 1:
        sys.exit("usage: pe-subsystem.py [--icon] FILE")
    try:
        # No newline: Git Bash on Windows would keep the \r of a \r\n in $(...).
        if resources:
            sys.stdout.write("yes" if has_icon(args[0]) else "no")
        else:
            sys.stdout.write(subsystem(args[0]))
    except (OSError, ValueError, KeyError, struct.error) as e:
        sys.exit("pe-subsystem: %s: %s" % (args[0], e))
