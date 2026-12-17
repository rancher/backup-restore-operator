# Architecture

This document explains the design decisions, constraints, and patterns that shape the automation-core system.

## Design Goals

1. **Single source of truth**: Update CI/CD logic once, apply to all branches
2. **Branch-specific values, kept by no one**: each branch's k3s versions, Go and action pins are resolved for it when gero renders
3. **Security compliance**: Respect GitHub Actions and SLSA attestation requirements
4. **Maintainability**: Clear patterns, minimal duplication, easy to understand
5. **Pinned references**: every branch calls a fixed commit of automation-core, so a bad push here reaches no branch until its pull request is merged

## The Hybrid Approach

We use **two patterns**: composite actions hold the steps, and rendered templates hold every workflow, written out in full on each branch.

### Pattern 1: Composite Actions

**What:** Reusable action definitions in `actions/` directory

**When to use:**
- Encapsulated, focused functionality (check semver, compute tags, run goreleaser)
- No OIDC context required
- Can be called from any branch without attestation issues
- A composite action cannot call a sibling at the commit it was itself called at, so one that calls another does so at `@automation-core`

**How they work:**
```yaml
- uses: rancher/backup-restore-operator/actions/check-semver@<commit of automation-core>
  with:
    tag: ${{ github.ref_name }}
```

**Examples:** build-deps, test-deps, sync-bin-deps, check-semver, compute-branch-tags, run-goreleaser, undraft-release, resolve-chart-release, push-to-charts-v1, stage-charts-v2

**Security:** Safe to call from anywhere - no OIDC binding concerns

---

### Pattern 2: Rendered Templates

**What:** Workflow templates rendered to release branches with branch-specific values

**When to use:** every workflow of a release branch.
- **REQUIRED** for workflows that generate SLSA attestations (release.yaml)
- The rest are rendered too, rather than kept as reusable workflows, below

**How they work:**
1. Templates in `templates/` with `<% name %>` placeholders, listed in `gero.yaml`
2. gero takes the branches, and every value that differs between them, from the central config and each branch's `go.mod`
3. `gero workflows render` writes a branch's files, which reach the branch as a pull request

**Examples:** release.yaml (SLSA required), ci.yaml (branch-specific K3S versions and Go image), head-builds.yaml, push-to-charts.yaml, fossa.yml

**Security:** SLSA attestation workflows MUST execute on the tagged branch for OIDC binding

---

## Why Not Just Use Reusable Workflows for Everything?

**The SLSA Attestation Problem:**

GitHub Actions SLSA attestation uses OIDC (OpenID Connect) tokens to prove provenance. These tokens include:
- Repository name
- **Workflow ref** (branch/tag where workflow file lives)
- Job details

When a workflow on `main` calls a reusable workflow on `automation-core`:
- OIDC token cites `automation-core` as the workflow source
- SLSA attestation records `automation-core` as the build source
- **Problem:** The tag `v10.0.0` was pushed to `release/v10.x`, not `automation-core`
- **Result:** Attestation integrity fails - source branch doesn't match tag location

**Solution:** For attestation workflows, the workflow file MUST exist on the tagged branch.

This is why `release.yaml` is a rendered template, not a reusable workflow.

### Why Not Reusable Workflows for the Rest?

CI and head builds were reusable workflows here, called from a rendered stub. They are rendered in full instead:

- **gero pins the actions.** A reusable workflow's own pins were kept by hand, and the actions it called rolled with `@automation-core`; in a template, each action is written through gero's `action` resolver, which pins it, and BRO's own are called at `<% automationCore %>`, the commit gero renders from.
- **No inputs to thread through.** The stub passed the k3s versions and the Go image as inputs; a template reads them directly.
- **One level.** The file on the branch is what runs, and its checks are named after its jobs alone.

The release workflow runs the CI jobs through `./.github/workflows/ci.yaml`, the rendered copy on the tagged commit, so the jobs are written once.

---

## Security Boundaries

### What MUST Stay on Release Branches

**1. Vault Secret Reading**
```yaml
- name: "Read vault secrets"
  uses: rancher-eio/read-vault-secrets@v3
  with:
    secrets: |
      secret/data/github/repo/${{ github.repository }}/dockerhub/rancher/credentials ...
```

**Why:** Vault paths are scoped per-repo and per-branch context. The OIDC token must prove the request comes from the authorized branch.

**2. SLSA Attestation**
```yaml
- name: Attest build provenance
  uses: actions/attest@v4.1.0
  with:
    subject-path: dist/backup-restore-operator_*
```

**Why:** OIDC binding requirement - attestation must cite the tagged branch as source.

### What CAN Live in automation-core

- Composite actions (no OIDC context)
- Build/test logic
- Utility functions

---

## Rendering with gero

[gero](https://github.com/rancher/orbs-automation) renders the templates. Nothing here holds a value that differs between branches:

| Value | Where gero takes it from |
|---|---|
| The branches | The project's lines in the central config, less those past their end of life |
| k3s versions | The line's Kubernetes range in the central config, then the newest stable k3s release of each end |
| Go | The toolchain the branch's `go.mod` pins |
| Action pins | The newest stable release of each action a template writes as `<% action:owner/repo@vN %>` that the `vN` accepts |
| automation-core refs | The commit of automation-core the render is made from |

A value that was kept by hand for each branch fell behind as Renovate and people changed the branch, and the next deploy moved the branch back. A value resolved when rendering does not.

### Pinned to a Commit

A rendered workflow calls this branch's actions at the commit it was rendered from, not at `@automation-core`. A change made here still reaches every branch, through the pull request of the next render, and a bad push here reaches none until that is merged. No tags are needed to freeze a branch: it keeps the commit it was given until its next pull request.

---

## Trade-offs and Alternatives Considered

### Why Not a Monorepo?

**Alternative:** Keep all workflows in each release branch

**Rejected because:**
- Duplication across 6+ branches
- Hard to keep in sync
- High maintenance burden
- Changes require PRs to every branch

**Our approach:** Templates kept once here, rendered onto each branch by gero

---

## Decision Log

**Why orphan branch?**
- Clean separation from application code
- No merge conflicts with feature branches
- Independent history

---

## Summary

This architecture balances:
- **Security** (SLSA attestation integrity)
- **Maintainability** (single source of truth)
- **Values that stay current** (resolved for each branch when gero renders)
- **Safety** (every branch pinned to a commit, changed only by a reviewed pull request)

The approach (actions + rendered templates) respects GitHub Actions security boundaries while minimizing duplication across release branches.
