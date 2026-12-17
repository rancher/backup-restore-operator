# automation-core - Backup and Restore Operator

Shared GitHub Actions workflows, composite actions and workflow templates for backup-restore-operator. Change them once here, and every release branch picks the change up.

## Structure

```
automation-core/
├── actions/           # Composite actions, called from any branch
├── templates/         # Workflow templates, rendered onto each release branch by gero
├── gero.yaml          # Which templates gero renders, and onto which lines
└── .github/workflows/ # Reusable workflows, and this branch's own FOSSA scan
```

## Three Patterns

**1. Composite Actions** - Call from any branch
```yaml
uses: rancher/backup-restore-operator/actions/check-semver@<commit of automation-core>
```

**2. Reusable Workflows** - For CI and head builds, called from a rendered stub
```yaml
uses: rancher/backup-restore-operator/.github/workflows/ci.yaml@<commit of automation-core>
with:
  k3s_versions: '["v1.34.13-k3s1", "v1.36.8-k3s1"]'
```

**3. Rendered Templates** - For the release workflow, which must live on the tagged branch for SLSA attestation, and the stubs that call the reusable workflows

## Rendering the Workflows

[gero](https://github.com/rancher/orbs-automation) renders `templates/` onto each release branch. `gero.yaml` lists the templates, and everything that differs between branches comes from the central config and from the branch itself:

- **The branches:** each line of the project in the central config that is not past its end of life
- **k3s versions:** the newest stable k3s release of the line's lowest and highest Kubernetes minor
- **Go:** the toolchain the branch's `go.mod` pins
- **Action pins:** every `uses:` line, pinned to the newest stable release the template accepts
- **automation-core refs:** the commit of automation-core the render is made from

From a clone of the repository:

```sh
gero workflows render --branch release/v11.x --out /tmp/rendered   # or --line v2.15
```

Copy the files under `/tmp/rendered` onto the branch and open a pull request. `gero workflows sync` is the command that opens those pull requests for every branch.

## Common Tasks

**Change a workflow on every branch:** edit its template, merge it to automation-core, then render each branch.

**Add a release branch:** add the line's branch to the project in the central config (`config/backup-restore-operator.yaml` in orbs-automation). Nothing changes here.

**Update k3s, Go or an action:** nothing to edit. The next render takes the newest stable release.

**Render a template for some lines only:** give its entry in `gero.yaml` a range, such as `lines: {since: v2.15}`.

## Documentation

- [ARCHITECTURE.md](docs/ARCHITECTURE.md) - Design decisions
- [templates/README.md](templates/README.md) - Template syntax and the values a template reads

## Available Actions

- `check-semver` - Parse semver from tag
- `compute-branch-tags` - Calculate branch tags
- `run-goreleaser` - Execute goreleaser
- `undraft-release` - Undraft release
- `build-deps` / `test-deps` - CI dependencies
- `install-tools` - Install the tools `.bin-deps.yaml` pins

## Available Workflows

- `ci.yaml` - Lint, build, test
- `head-builds.yaml` - Prerelease images
- `fossa.yml` - FOSSA scan of this branch
