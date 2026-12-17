# Workflow Templates

The workflow templates [gero](https://github.com/rancher/orbs-automation) renders onto each release branch, as `../gero.yaml` lists them. Each one is written to `.github/workflows/` under its own name less `.tmpl`.

## Templates

| Template | Renders | Why it is rendered |
|---|---|---|
| `ci.yaml.tmpl` | A stub that calls the reusable `ci.yaml` | Its k3s versions and Go image differ between branches |
| `release.yaml.tmpl` | The release workflow, inline | It signs, attests and reads Vault, so it must live on the tagged branch |
| `head-builds.yaml.tmpl` | A stub that calls the reusable `head-builds.yaml` | It pins the commit of automation-core it calls |
| `fossa.yml.tmpl` | The FOSSA scan, inline | It reads Vault |

## Syntax

A template is the workflow file as written, with placeholders in `<% %>`:

```yaml
    uses: rancher/backup-restore-operator/.github/workflows/ci.yaml@<% automationCore %>
    with:
      k3s_versions: '["<% k8sMin|k3s|replaceall:+=- %>", "<% k8sMax|k3s|replaceall:+=- %>"]'
      go_image: 'go<% goMinor %>'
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

This repository's own workflows and actions are pinned with `@<% automationCore %>`, which gero leaves as the commit.

## Changing a Template

1. Edit the `.tmpl` file.
2. Render a branch from your clone and check the result: `gero workflows render --branch release/v11.x --out /tmp/rendered`.
3. Merge the change to automation-core, then render each branch.

## Adding a Template

1. Add `new-workflow.yaml.tmpl` to this directory.
2. Add `- {template: templates/new-workflow.yaml.tmpl}` to `../gero.yaml`, with `lines: {since: ..., until: ...}` if only some lines get it, and `path:` if it is written somewhere other than `.github/workflows/new-workflow.yaml`.
