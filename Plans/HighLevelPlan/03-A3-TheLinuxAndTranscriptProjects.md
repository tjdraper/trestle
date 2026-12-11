# A3. The Linux and transcript projects

**Phase A: Foundations** · Engine, 1 session

References like §3 point to [00-Info.md](00-Info.md). Done on Clu.

- **`Linux/`:** a CMake project with an empty Qt 6 Quick window, copied from Locus Git Gui's `Linux/` setup: `bin/build`, `bin/test`, `bin/run`, warnings as errors, `clang-format`, `clang-tidy`, `qmllint`, and the Ubuntu 22.04 container build. `Linux/packaging/` already holds the icon from A1, `trestle.svg` and `icons/<size>/trestle.png`; the window and the `.desktop` entry use it, as Locus Git Gui's `src/CMakeLists.txt` does.
- **`Linux/AGENTS.md`,** adapted from Locus Git Gui's: building, tests, logs, threads, layout, colors, and using Clu.
- **`Transcript/`:** an empty page that the build turns into a bundle, with its linter and formatter. Decide here whether it's TypeScript with a build step or plain JavaScript, and record it in AGENTS.md. D1 picks the libraries.
- **`Scripts/build-and-test.sh`** builds and tests the Linux app, the Go module, and the transcript on Clu, and the transcript on Ivy too.

**Done when:** `Scripts/build-and-test.sh` passes with zero warnings on Clu and on Ivy, and the Linux app builds in the Ubuntu 22.04 container.
