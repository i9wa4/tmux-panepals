# version — print the build version

Usage:

```sh
panepals version
panepals --version
panepals help version
```

Both version forms print one line. Releases and tagged Go module installs
print the version. Development builds print the short source revision when
available.

```text
panepals vX.Y.Z
panepals dev (abc1234)
panepals dev (unknown)
```
