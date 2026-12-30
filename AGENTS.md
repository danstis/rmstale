# Project Overview

This repository contains `rmstale`, a small command line tool written in Blood that removes stale files from a directory tree.

## Coding Style

- Use the Blood version pinned in `package.blood` (`toolchain`), with Clang 16+.
- Run `blood check` and `blood lint` before committing.
- Keep the code cross-platform. `native/syslog_shim.c` is the only C code; it writes to the OS log.
- Indent Blood and C with four spaces, YAML/JSON/Markdown with two (per `.editorconfig`).
- Follow existing commit message convention (`type: description`).

## Testing Style

- Ensure `blood test` passes before submitting changes.
- Add or update tests whenever modifying code.
- **Tests MUST NOT touch real file paths.** This program deletes files. Provide `std.sys.MemFs` for the file system; never `std.sys.Host`, `std.sys.SystemFs` or a temporary directory, and do not run the built binary against real paths to check behaviour.
