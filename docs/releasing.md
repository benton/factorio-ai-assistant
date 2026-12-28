# Releasing

One version number covers the mod and the companion programs.

1. Set the version in `internal/mcpserver/server.go`, `mod/factorio_mcp/info.json`
   and `mod/factorio_mcp/fmcp/version.lua`, and add an entry at the top of
   `mod/factorio_mcp/changelog.txt`. Tests fail if they disagree.
2. Test: `go test ./...`, then `scripts/integration.sh`, which installs the
   packaged mod zip in a headless Factorio, and
   `FMCP_SOFTMOD=1 scripts/integration.sh`.
3. Look at the packages: `go run ./cmd/fmcp-release` writes them to `dist/`.
4. Push the commit and a `v<version>` tag to GitHub. The Release workflow tests,
   packages and creates a **draft** release. Check it and publish it.
   To try the workflow first, use a tag like `v1.2.3-rc.1`: same packages, marked
   as a pre-release.
5. Upload `factorio-ai-assistant_<version>.zip` from that release to the
   [mod portal](https://mods.factorio.com/). The first time, also set the
   description (`mod/factorio_mcp/README.md`), category *Utilities*, licence
   MIT, source URL and thumbnail there. The mod's name can't be changed later.

Publish the GitHub release first: the portal page links to it.
