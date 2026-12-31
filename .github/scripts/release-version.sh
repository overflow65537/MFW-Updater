#!/usr/bin/env bash
set -euo pipefail

# Keep the three numeric components representable in a Windows VERSIONINFO.
part='(0|[1-9][0-9]{0,4})'
suffix='[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*'
pattern="^v$part\.$part\.$part(-$suffix)?$"
if [[ ! $VERSION =~ $pattern ]] || (( BASH_REMATCH[1] > 65535 || BASH_REMATCH[2] > 65535 || BASH_REMATCH[3] > 65535 )); then
  echo 'Expected vMAJOR.MINOR.PATCH with optional -prerelease and components in 0..65535' >&2
  exit 1
fi
if [[ $GITHUB_EVENT_NAME == workflow_dispatch && $DRY_RUN != true && $GITHUB_REF != refs/heads/main ]]; then
  echo 'Manual publication must run on main' >&2
  exit 1
fi

tagged=false
if commit=$(git rev-parse --verify --quiet "refs/tags/$VERSION^{commit}"); then
  if [[ $commit != "$GITHUB_SHA" ]]; then
    echo "Tag $VERSION points to a different commit" >&2
    exit 1
  fi
  tagged=true
elif [[ $GITHUB_EVENT_NAME == push ]]; then
  echo "Missing release tag $VERSION" >&2
  exit 1
fi

echo "version=$VERSION" >> "$GITHUB_OUTPUT"
echo "tagged=$tagged" >> "$GITHUB_OUTPUT"
