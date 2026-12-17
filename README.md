# automation-core - Backup and Restore Operator

Composite actions and workflow templates for backup-restore-operator. Change them once here, and every release branch picks the change up.

## Structure

```
automation-core/
├── actions/           # Composite actions, called from any branch
├── templates/         # Workflow templates, rendered onto each release branch by gero
└── gero.yaml          # Which templates gero renders, and onto which lines
```

This branch has no workflows of its own: every workflow lives on the release branches, rendered from `templates/`.

## Two Patterns

**1. Composite Actions** - The steps, called from the rendered workflows
```yaml
uses: rancher/backup-restore-operator/actions/check-semver@<commit of automation-core>
```

**2. Rendered Templates** - Every workflow of a release branch, written out in full on the branch: CI, head builds, the release, the charts push and the FOSSA scan

## Rendering the Workflows

[gero](https://github.com/rancher/orbs-automation) renders `templates/` onto each release branch. `gero.yaml` lists the templates, and everything that differs between branches comes from the central config and from the branch itself:

- **The branches:** each line of the project in the central config that is not past its end of life
- **k3s versions:** the newest stable k3s release of the line's lowest and highest Kubernetes minor
- **Go:** the toolchain the branch's `go.mod` pins
- **Action pins:** every `uses:` line, pinned to the newest stable release the template accepts
- **automation-core refs:** the commit of automation-core the render is made from

From a clone of the repository, with the branch to render checked out:

```sh
gero workflows render release/v11.x   # or the line, v2.15; --out <dir> writes elsewhere
```

The files are written into the clone; commit them and open a pull request. `gero workflows sync` is the command that opens those pull requests for every branch.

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
- `install-tools` - Install helm and yq
- `sync-bin-deps` - Install the tools `.bin-deps.yaml` pins, at the commit the action is called at
- `resolve-chart-release` - Resolve and check the release whose charts are pushed
- `charts-app-token` - Mint a token for rancher/charts
- `push-to-charts-v1` - Open the rancher/charts pull request of a release (charts v1)
- `stage-charts-v2` - Stage the charts of a release in rancher/charts (charts v2)

The workflows each branch gets are listed in [templates/README.md](templates/README.md).
