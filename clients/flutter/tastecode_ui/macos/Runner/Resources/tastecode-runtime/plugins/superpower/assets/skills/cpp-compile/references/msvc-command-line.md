# MSVC Command-Line C++ Compile

Source: Microsoft Learn, "Walkthrough: Compiling a native C++ program on the command line" for MSVC 17.0:
https://learn.microsoft.com/en-us/cpp/build/walkthrough-compiling-a-native-cpp-program-on-the-command-line?view=msvc-170

## Required Environment

- Visual Studio with the "Desktop development with C++" workload, or Build Tools for Visual Studio.
- Use a Visual Studio Developer Command Prompt, Native Tools Command Prompt, or an equivalent environment initialized by Visual Studio scripts.
- A plain `cmd.exe` or PowerShell window is not enough unless the MSVC environment variables are initialized.

## Verify MSVC

Run:

```cmd
cl
```

Ready state:

- Output mentions Microsoft C/C++ Optimizing Compiler.
- Usage includes `cl [ option... ] filename...`.

Do not compile yet if:

- `'cl' is not recognized as an internal or external command`.
- Compiler error C1034 appears because include paths are missing.
- Linker error LNK1104 appears because library paths are missing.

These usually mean the developer command prompt/environment is not set up correctly, or the MSVC installation is incomplete.

## Simple Compile

```cmd
cl /EHsc hello.cpp
```

What it does:

- Compiles `hello.cpp` to `hello.obj`.
- Links `hello.obj` to `hello.exe`.
- `/EHsc` enables standard C++ exception handling behavior and should be present for normal C++ code.

Run:

```cmd
hello
```

## Multiple Files

```cmd
cl /EHsc file1.cpp file2.cpp file3.cpp
```

By default, MSVC names the executable after the first source file, such as `file1.exe`.

Named output:

```cmd
cl /EHsc file1.cpp file2.cpp file3.cpp /link /out:program1.exe
```

## Warnings

Prefer warnings for real work:

```cmd
cl /W4 /EHsc file1.cpp file2.cpp file3.cpp /link /out:program1.exe
```

Use `/W3` if the project is too noisy or follows Microsoft defaults; use `/W4` for stricter checks.

## Language Mode

- `.cpp` is treated as C++ by default.
- `.c` is treated as C by default.
- Use `/TP` to force all inputs to compile as C++.

## Troubleshooting

- Source file missing: run `dir` and confirm the `.cpp` file is in the current directory, not saved as `.cpp.txt`.
- `cl` not recognized: switch to a Developer Command Prompt or initialize the Visual Studio build environment.
- C1034 or LNK1104: environment paths or install components are wrong; verify Visual Studio C++ workload or Build Tools.
- Compiler/linker diagnostics: fix the first concrete source, header, or library diagnostic before retrying broad changes.
- For larger projects, prefer CMake, MSBuild, NMAKE, Make, or Ninja instead of hand-writing a long `cl` line.
