# 56.7.15 local source supplements

The server accepts its normal indexed script cache first. For a small number of
training, wedding, Arbitrator and World Boss maps, a compact cache can contain
the index but omit the actual authored script. These features now require the
original, matching local script data; the repository does not redistribute the
missing proprietary map/dungeon script cells.

Users who have authorization to use their own matching full, unwrapped
`Script.inner.pvf` can generate the exact missing scripts locally:

    cd server
    go run ./cmd/native-supplement567 -pvf <your-local-Script.inner.pvf> -out <private-output-directory>

Set `DNF_NATIVE_SUPPLEMENT_567_DIR` to that same private output directory before
running the server, if the normal indexed archive lacks these scripts. For
example, on PowerShell:

    $env:DNF_NATIVE_SUPPLEMENT_567_DIR = 'C:\path\to\your\private-output-directory'

The generator checks every indexed path and expected SHA-256 before writing;
the runtime independently validates the original typed cell digest and exact
expected source digest. A missing or mismatched file remains an explicit
source error; no substitute map, monster, or reward is invented. If the
current complete archive already includes the matching script, no supplement
is required.

Keep your generated cache, original PVF, game client, account data, saves,
runtime logs, and packet captures outside Git. The local output directory may
contain game data and should not be included in contributions or distributed.
