#!/usr/bin/env bash
# Prints the GitHub step outputs "name", "ref", "version" and "labels" for one
# image of this repository: name is ghcr.io/<owner>/<repo><suffix>, version is
# the pushed tag without its leading "v" and ref is <name>:<version>. Used by release.yaml; image-ref_test.sh pins its behavior.
#
# Usage: image-ref.sh <suffix>   ("" for the api, -worker, -cerbos)
#
# Refuses a tag that is not vMAJOR.MINOR.PATCH (with an optional
# -prerelease), so a stray tag never publishes an image. TAG_PREFIX (for
# example "api-", set by a service generated inside a monorepo) must then
# precede the tag, and is not part of the version.
set -euo pipefail

suffix="${1-}"
ref_name="${GITHUB_REF_NAME:?GITHUB_REF_NAME is not set}"
prefix="${TAG_PREFIX-}"
tag="${ref_name#"$prefix"}"

if [[ "$tag" == "$ref_name" && -n "$prefix" ]] ||
	[[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
	echo "image-ref.sh: tag '$ref_name' is not ${prefix}vMAJOR.MINOR.PATCH; refusing to publish" >&2
	exit 1
fi

# Registry paths must be lowercase; GitHub owner and repository names may not be.
repository="${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is not set}"
repository="${repository,,}"
version="${tag#v}"

echo "name=ghcr.io/${repository}${suffix}"
echo "ref=ghcr.io/${repository}${suffix}:${version}"
echo "version=${version}"
{
	echo "labels<<EOF"
	echo "org.opencontainers.image.source=${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY}"
	echo "org.opencontainers.image.revision=${GITHUB_SHA:?GITHUB_SHA is not set}"
	echo "org.opencontainers.image.version=${version}"
	echo "EOF"
}
