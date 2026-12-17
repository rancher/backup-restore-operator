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
          - '<% k3s:$k8sMin|replaceall:+=- %>'
          - '<% k3s:$k8sMax|replaceall:+=- %>'
...
      - uses: <% action:actions/checkout@v7 %>
      - uses: rancher/backup-restore-operator/actions/build-deps@<% automationCore %>
```

- gero changes only what is in a placeholder: every other line, plain `uses:` lines included, is written as it is.
- A placeholder is a name or a resolver, then modifiers after a pipe, applied left to right. Modifiers only respell a value; a resolver asks GitHub for one.
- There are no conditions or loops: a template differs between branches only through the names it reads.
- `<%%` is a literal `<%`.

The names these templates read:

| Name | Value |
|---|---|
| `automationCore` | The commit of automation-core the render is made from |
| `k8sMin`, `k8sMax` | The line's Kubernetes range, such as `1.34` |
| `goMinor` | The minor of the Go toolchain the branch's `go.mod` pins, such as `1.27` |
| `line`, `major`, `branch` | The branch's Rancher line, such as `v2.15`, the major of BRO it releases, such as `11`, and the branch |

The resolvers:

| Resolver | Value |
|---|---|
| `k3s:$k8sMin` | The newest stable k3s release of a Kubernetes minor, such as `v1.34.13+k3s1`. `replaceall:+=-` writes it as the k3s image is tagged, `v1.34.13-k3s1` |
| `action:owner/repo[/path]@version` | The action pinned to its newest stable release that the version takes |

A resolver's input is written as it is, such as `k3s:1.34`, unless it is a name, written with a `$`: `k3s:$k8sMin` is the line's lowest minor. gero's documentation lists every name and resolver a template may use.

Each rendered file starts with a header gero writes, naming the template, so a template needs none of its own.

## Action Pins

Write an action through the `action` resolver, with the version it accepts:

```yaml
        uses: <% action:actions/checkout@v7 %>
```

gero writes the newest stable release of it, pinned to its commit, in the form Renovate reads:

```yaml
        uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
```

A plain `uses: actions/checkout@v7` is left as it is. This repository's own actions are called with `@<% automationCore %>`, which gero writes as the commit of automation-core the render is made from.

## Changing a Template

1. Edit the `.tmpl` file.
2. Commit it on a local branch, render a branch from it, and check the result: `gero workflows render release/v11.x --config-ref <your branch> --out /tmp/rendered`.
3. Merge the change to automation-core, then render each branch.

## Adding a Template

1. Add `new-workflow.yaml.tmpl` to this directory.
2. Add `- {template: templates/new-workflow.yaml.tmpl}` to `../gero.yaml`, with `lines: {since: ..., until: ...}` if only some lines get it, and `path:` if it is written somewhere other than `.github/workflows/new-workflow.yaml`.
