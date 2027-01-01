# Source-bound local resource generation

This tool uses the already-installed, authorized, read-only local PVF library.
It does not fetch, modify, redistribute, or install a client or game data.
Use only a copied local 56.7.15 client directory and disposable cache.
Build with the local .NET 10 SDK:

dotnet build tools/ember567-source/Probe.csproj -c Release -p:PvfLibraryDir=<local authorized PVF library directory>

Run the resulting Probe.dll with: copied-client-directory cache-directory output-directory.
The server catalog accepts only the pinned 30-file digest set and matching script-cache source.
Keep generated output out of Git. The current-source test takes DNF_TEST_CONQUEST_CACHE and DNF_TEST_EMBER_SOURCE.
The catalog alone does not publish a channel or enable a live run.
