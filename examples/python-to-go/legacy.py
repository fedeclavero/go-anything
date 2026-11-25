#!/usr/bin/env python3
"""A small byte-oriented CLI whose behavior is the migration seam."""
import sys

if len(sys.argv) > 1 and sys.argv[1] == "fail":
    sys.stderr.buffer.write(b"invalid request\n")
    sys.exit(3)

sys.stdout.buffer.write(b"message: " + sys.stdin.buffer.read())
