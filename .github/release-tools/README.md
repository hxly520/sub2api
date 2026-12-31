# Release helper tools

The private release workflow uses these helpers to build the frontend once, build each target with GoReleaser OSS, verify all archives, build Linux images with Docker Buildx, and publish existing archives and checksums. All application build jobs use the same source commit peeled from the requested private annotated tag. Full releases produce five binary archives and GHCR linux/amd64 and linux/arm64 manifests. DockerHub is only used when its credentials are configured. Simple mode is amd64-only; it is not the default for private production releases.

The first job validates that the selected ref is an annotated `vX.Y.Z-52t.N` tag on the correct private main lineage and that its application tree has a matching `backend/cmd/server/VERSION`. The same exact tag must pass the quality and security workflows. Private images publish only version-specific tags; `latest` and major/minor aliases stay unchanged in both build modes. Follow [the private release runbook](../../docs/PRIVATE_RELEASE_RUNBOOK_CN.md) before any real publication.

Go caches are isolated by target and refreshed on each source commit, with fallback to the preceding target cache. Save uses the original restore key, even if a build hook changes `go.sum`. Matrix jobs upload uniquely named artifacts. The publishing job extracts only the regular Linux binary from each verified archive and restores its executable permission before constructing Docker contexts. QEMU remains limited to runtime-image instructions. DockerHub images are omitted when its credentials are absent; GHCR is always retained. Simple mode still publishes only the amd64 GHCR image and the simple release description.

A tag push is rejected in `prepare`, before anything is built or published, unless `backend/cmd/server/VERSION` at the tagged commit already equals the tag version: commit the VERSION bump first, then tag that commit. Source builds of the tag (`go build`, GitHub source archives, Docker builds without `.git`) embed that file. Private releases also enforce this identity in `validate-release-source`; no manual VERSION-mismatch bypass is exposed.

All build jobs use the commit resolved by `prepare`, including a manual release's selected tag. Helper scripts come from the workflow revision and are passed as a run-local artifact, so older application tags do not need to contain the new scripts. The workflow serializes release runs.

## Validate without publication

From a branch containing this workflow:

```bash
gh workflow run release.yml --ref <workflow-ref> \
  -f tag=<existing-private-annotated-tag> -f dry_run=true -f simple_release=false
```

A dry run builds all selected archives and both runtime images, verifies artifact provenance and produces the final checksum file. It exports images locally as OCI archives instead of pushing them. It skips registry logins, GitHub Release publication, DockerHub description updates, and Telegram notifications. Test the simple path separately with `simple_release=true`.

Dry-run artifacts are available in the Actions run, including `release-dry-run-report`. Compare job start/end times, GoReleaser's build duration and cache restore results. Do not present an initial cold-cache run as a warmed-cache benchmark; publishing network time is not measured by dry runs.

Helper checks:

```bash
python -m pip install -r .github/release-tools/requirements-release.txt
python -m unittest discover -s .github/release-tools -p 'test_release_matrix.py'
bash -n .github/release-tools/release-images.sh
```

A manually dispatched `release.yml` run supports `dry_run=true` and still requires a valid existing private annotated tag. It builds local OCI archives and a check report without publishing or advancing main. A branch name does not bypass tag validation. Do not push a new matching tag just to test a build: any matching tag push triggers the real release workflow. Check that repository `SIMPLE_RELEASE` is not set to `true` when a full matrix is required.
