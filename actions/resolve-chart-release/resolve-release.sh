#!/usr/bin/env bash
# Resolves the BRO release whose charts are pushed, for both the charts v1 and v2
# workflows, and checks that it is one this branch may push.
#
# The charts are pushed only for a release that:
#   - has a tag that looks like vX.Y.Z or vX.Y.Z-rc.N,
#   - is of the major this branch releases, so a tag of another series is never
#     pushed with the wrong charts flavour or to the wrong rancher/charts branch,
#   - is published and has its chart archives: the release is made public after
#     the images are pushed, and its chart archives are made by the release itself,
#     so a release that has both is a release that finished.
#
# Usage: resolve-release.sh <tag> <expected major>
#
# Environment:
#   GH_TOKEN           can read the releases of the repository
#   GITHUB_REPOSITORY  the repository, such as rancher/backup-restore-operator
#   GITHUB_OUTPUT      optional: tag, version and prerelease are written to it
#
# Requires gh on PATH.
set -euo pipefail

fail() {
  echo "::error::$1" >&2
  exit 1
}

TAG=${1:-}
EXPECTED_MAJOR=${2:-}
REPOSITORY=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is missing}

[ -n "$TAG" ] || fail "No tag given: dispatch the workflow with a tag, or run it from a release event"

[[ "$TAG" =~ ^v([0-9]+)\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] ||
  fail "The tag '$TAG' must look like vX.Y.Z or vX.Y.Z-rc.N"
major=${BASH_REMATCH[1]}

if [ -n "$EXPECTED_MAJOR" ] && [ "$major" != "$EXPECTED_MAJOR" ]; then
  fail "The tag $TAG is of major $major, but this branch releases major $EXPECTED_MAJOR: run the workflow from the branch of that series"
fi

version=${TAG#v}
main_archive="rancher-backup-${version}.tgz"
crd_archive="rancher-backup-crd-${version}.tgz"

# gh's own --jq is used, not jq, so this runs in images that have gh alone.
# A release that is still a draft is not visible to a token that only reads.
release=$(gh release view "$TAG" --repo "$REPOSITORY" --json tagName,isDraft,assets \
  --jq "[.tagName, .isDraft, any(.assets[]; .name == \"$main_archive\"), any(.assets[]; .name == \"$crd_archive\")] | @tsv" 2>/dev/null) ||
  fail "There is no published release for the tag $TAG in $REPOSITORY"
IFS=$'\t' read -r release_tag is_draft has_main has_crd <<<"$release"

[ "$is_draft" = false ] ||
  fail "The release $TAG is still a draft: its images may not be published yet"

[ "$release_tag" = "$TAG" ] ||
  fail "The release of the tag $TAG is for the tag $release_tag"

missing=()
[ "$has_main" = true ] || missing+=("$main_archive")
[ "$has_crd" = true ] || missing+=("$crd_archive")
[ "${#missing[@]}" -eq 0 ] ||
  fail "The release $release_tag has no ${missing[*]}, so it did not finish"

if [[ "$version" == *-* ]]; then prerelease=true; else prerelease=false; fi

echo "Resolved release $release_tag (major $major, prerelease $prerelease)" >&2
if [ -n "${GITHUB_OUTPUT:-}" ]; then
  {
    echo "tag=$release_tag"
    echo "version=$version"
    echo "prerelease=$prerelease"
  } >> "$GITHUB_OUTPUT"
fi
echo "$release_tag"
