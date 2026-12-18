# push-to-charts-v1

Charts v1 (Rancher 2.15 and older): opens a PR against a `dev-v2.x` branch of [rancher/charts](https://github.com/rancher/charts) that moves the `rancher-backup` package to a BRO release. Lines from Rancher 2.16 use charts v2 and the `stage-charts-v2` action instead.

## Trigger

The action is called by `push-to-charts.yaml`, rendered by gero from `templates/push-to-charts-v1.yaml.tmpl` onto each charts v1 release branch. That workflow runs on `release: published` and on `workflow_dispatch` with a tag.

A release event runs the workflow file of the **tagged commit**, not the default branch, so each branch carries its own copy, and a release only ever starts the flavour of its own line. To push a release by hand, dispatch it from the branch of its series:

```bash
gh workflow run push-to-charts.yaml --ref release/v11.x -f tag=v11.0.3-rc.2
```

The workflow resolves the release with `resolve-chart-release`, which refuses a tag of another major, and passes the rancher/charts branch as `dev-<line>`, rendered from the branch's Rancher line. A new line needs no change here.

## Local usage

```bash
./actions/push-to-charts-v1/run-local.sh \
  --charts-dir /path/to/rancher/charts \
  --tag v9.0.2-rc.5 \
  --charts-branch dev-v2.13 \
  [--dry-run] \
  [--remote upstream]
```

`--dry-run` runs all local git work (commits to your charts clone) but skips push and PR creation.

## Step sequence

| Script | What it does |
|---|---|
| `remove-previous-rc.sh` | `make remove` for the previous RC charts version. No-op if base BRO version changed or old version was not a prerelease. |
| `update-package-yaml.sh` | Updates `url` and `additionalCharts[0].upstreamOptions.url` to the new release artifacts. Bumps charts version (minor or patch) unless the base BRO version is unchanged (RC→RC or RC→stable). |
| `update-patches.sh` | Updates `appVersion` in `Chart.yaml.patch`, then runs `make prepare`, `make patch`, `make clean`. |
| `generate-assets.sh` | Runs `make charts USE_CACHE=true`. |
| `update-release-yaml.sh` | Prepends the new combined version (`{charts_version}+up{bro_version}`) to `rancher-backup` and `rancher-backup-crd` entries in `release.yaml`. |
| `create-pr.sh` | Pushes the branch and opens a PR against the target branch in rancher/charts. |

## Version bump rules

| Transition | Charts version |
|---|---|
| `9.0.1` → `9.0.2-rc.1` | patch bump: `108.0.1` → `108.0.2` |
| `9.0.2-rc.1` → `9.0.2-rc.5` | no bump: stays `108.0.2` |
| `9.0.2-rc.5` → `9.0.2` | no bump: stays `108.0.2` |
| `9.0.2` → `9.1.0-rc.1` | minor bump: `108.0.2` → `108.1.0` |
| `9.x.x` → `10.0.0-rc.1` | major bump: `108.x.x` → `109.0.0` |

## Key env vars

| Var | Description |
|---|---|
| `TAG` | BRO release tag (e.g. `v9.0.2-rc.5`) |
| `TARGET_BRANCH` | rancher/charts branch the PR targets (e.g. `dev-v2.13`) |
| `CHARTS_DIR` | Path to local rancher/charts clone |
| `CHARTS_REMOTE` | Remote name in `CHARTS_DIR` (default: `origin`) |
| `DRY_RUN` | Set to `true` to skip push and PR creation |
| `SOURCE_REPO` | Source repo for PR body (default: `rancher/backup-restore-operator`) |

## GHA prerequisites

The `charts-app-token` action reads a GitHub App credential from Vault at:

```
secret/data/github/repo/rancher/backup-restore-operator/github/app-credentials
```

The app must have write access to `rancher/charts` to push branches and open PRs.
