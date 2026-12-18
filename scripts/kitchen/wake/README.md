# Kitchen wake detector

PocketSphinx v5.1.1 uses the release's generic CMU US English acoustic
model and the local pronunciations and keyword list in this directory.
PocketSphinx and the CMU model use BSD-style licenses. The helper uses
statically linked musl (MIT). The archive includes their notices. Only
the phrase `hey eve` can activate Kitchen. The other pronunciations
help reject similar sounds.

To build the ARMv7 bundle, get the [PocketSphinx v5.1.1 source archive](https://codeload.github.com/cmusphinx/pocketsphinx/tar.gz/refs/tags/v5.1.1)
and [Debian ARMhf musl-dev 1.2.5-3.1~deb13u1](https://deb.debian.org/debian/pool/main/m/musl/musl-dev_1.2.5-3.1~deb13u1_armhf.deb).
`scripts/kitchen/wake/build` checks both digests. The build uses CMake
3.25+, the workspace's NDK Clang, and the existing offline Go toolchain.

```bash
KITCHEN_WAKE_SOURCE=/path/to/pocketsphinx-v5.1.1.tar.gz \
KITCHEN_WAKE_MUSL=/path/to/musl-dev_armhf.deb \
scripts/kitchen/build 3.0.10
```

The resulting wireless application contains the helper and model. The
helper receives 20 ms frames of 16 kHz mono PCM over a private pipe from
LANovo and returns only detection timing. It opens no audio device or
network socket. Settings → Privacy offers opt-in and three sensitivity
levels. The prior personal templates are ignored.
