---
name: cpp-compile
description: "Compile, run, or troubleshoot local C/C++ programs with MSVC cl.exe, CMake, Make, or platform compiler tools."
---

# C++ Compile

Use when building, running, or debugging local C/C++ command-line programs, especially Windows/MSVC builds.

## Workflow

1. Identify host OS, compiler/toolchain, source files, build system, and desired output binary.
2. Prefer the project build system when present: CMake, MSBuild, NMAKE, Make, Ninja, or existing scripts.
3. For simple one-file or few-file MSVC builds, load `references/msvc-command-line.md`.
4. Verify the compiler is available before compiling:
   - Windows MSVC: `cl` must work from a Visual Studio Developer Command Prompt or initialized dev environment.
   - Windows MinGW/LLVM: verify `g++`, `clang++`, or project docs.
   - macOS/Linux: verify `clang++`, `g++`, `cmake`, `make`, or `ninja` as needed.
5. Compile with warnings enabled unless the project says otherwise.
6. Run the produced binary only when safe and expected; capture stdout/stderr and exit code.
7. If compile/link fails, report the first actionable diagnostic with file/line, missing tool/header/library, or environment issue.

## Defaults

- MSVC simple C++: `cl /W4 /EHsc main.cpp`
- MSVC named output: `cl /W4 /EHsc file1.cpp file2.cpp /link /out:program.exe`
- GCC/Clang simple C++: `c++ -Wall -Wextra -std=c++17 main.cpp -o program`
- CMake: configure in a separate build directory, then build from there.

Never continue past a missing compiler by inventing output. Fix or report the toolchain setup problem first.
