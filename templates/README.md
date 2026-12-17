# Workflow Templates

The workflow templates [gero](https://github.com/rancher/orbs-automation) renders onto each release branch, as `../gero.yaml` lists them. Each one is written to `.github/workflows/` under its own name less `.tmpl`, unless its entry gives a `path`. Every workflow is written out in full: none calls a reusable workflow on automation-core.

## Templates

| Template | Renders | Why it is rendered |
|---|---|---|
| `ci.yaml.tmpl` | Lint, build and integration tests, also run by the release workflow as `./.github/workflows/ci.yaml` | Its k3s versions and Go image differ between branches |
| `release.yaml.tmpl` | The release workflow | It signs, attests and reads Vault, so it must live on the tagged branch |
| `head-builds.yaml.tmpl` | Prerelease images of the branch head | It reads Vault, and pins the actions it calls |
| `fossa.yml.tmpl` | The FOSSA scan | It reads Vault |
| `push-to-charts-v1.yaml.tmpl` | The charts push to rancher/charts, for lines up to v2.15, at `push-to-charts.yaml` | Its rancher/charts branch and major differ between branches |
| `push-to-charts-v2.yaml.tmpl` | The charts staging in rancher/charts, for lines from v2.16, at `push-to-charts.yaml` | Its major differs between branches |

## Syntax

A template is the workflow file as written, with placeholders in `<% %>`:

```yaml
      image: ghcr.io/rancher/ci-image/go<% goMinor %>
...
        K3S_VERSION:
          - '<% k8sMin|k3s|replaceall:+=- %>'
          - '<% k8sMax|k3s|replaceall:+=- %>'
...
      - uses: rancher/backup-restore-operator/actions/build-deps@<% automationCore %>
```

- A placeholder is a name, then modifiers after a pipe, applied left to right.
- There are no conditions or loops: a template differs between branches only through the names it reads.
- `<%%` is a literal `<%`.

The names these templates read:

| Name | Value |
|---|---|
| `automationCore` | The commit of automation-core the render is made from |
| `k8sMin`, `k8sMax` | The line's Kubernetes range, such as `1.34` |
| `goMinor` | The minor of the Go toolchain the branch's `go.mod` pins, such as `1.27` |
| `line`, `major`, `branch` | The branch's Rancher line, such as `v2.15`, the major of BRO it releases, such as `11`, and the branch |

`k3s` turns a Kubernetes minor into the newest stable k3s release of it, such as `v1.34.13+k3s1`, and `replaceall:+=-` writes it as the k3s image is tagged, `v1.34.13-k3s1`. gero's documentation lists every name a template may read.

## Action Pins

Write an action with the version it accepts:

```yaml
        uses: actions/checkout@v7
```

gero writes the newest stable release of it, pinned to its commit:

```yaml
        uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
```

This repository's own actions are called with `@<% automationCore %>`, which gero writes as the commit. Write `uses:` with no space before the colon: gero does not pin a `uses :` line.

## Changing a Template

1. Edit the `.tmpl` file.
2. Render a branch from your clone and check the result: `gero workflows render release/v11.x --out /tmp/rendered`.
3. Merge the change to automation-core, then render each branch.

## Adding a Template

1. Add `new-workflow.yaml.tmpl` to this directory.
2. Add `- {template: templates/new-workflow.yaml.tmpl}` to `../gero.yaml`, with `lines: {since: ..., until: ...}` if only some lines get it, and `path:` if it is written somewhere other than `.github/workflows/new-workflow.yaml`.
