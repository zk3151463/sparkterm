#!/usr/bin/env bash
# Builds SparkTerm with MyGo, packages the outputs into release assets and
# can bump the version, push it and publish a GitHub Release in one go.
#
# Usage: scripts/package.sh [options]
#   -p, --platform <list>  Comma-separated platforms (default: windows/amd64)
#   -o, --out <dir>        Output directory (default: release)
#   -v, --version <x.y.z>  Set this version in mygo.json before building
#       --bump [part]      Bump the version: patch (default), minor or major
#       --release          Publish a GitHub Release (tag v<version>) with the
#                          packaged assets; uses GITHUB_TOKEN, GH_TOKEN or a
#                          stored git credential for github.com
#       --skip-build       Reuse the existing dist/ build
#       --skip-vet         Skip go vet
#       --no-zip           Do not create portable ZIP archives for Windows
#   -h, --help             Show this help
#
# With --bump or --version the script commits mygo.json as
# "chore(release): bump version to <x.y.z>"; with --bump, --version or
# --release it pushes the current branch first.
set -euo pipefail

cd "$(dirname "$0")/.."
ROOT="$(pwd)"

PLATFORMS="windows/amd64"
OUT="release"
SKIP_BUILD=0
SKIP_VET=0
NO_ZIP=0
PUBLISH=0
BUMP=""
NEW_VERSION=""

usage() {
	sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'
}

die() {
	printf 'package: %s\n' "$*" >&2
	exit 1
}

have() { command -v "$1" >/dev/null 2>&1; }

while [ $# -gt 0 ]; do
	case "$1" in
	-p | --platform)
		[ $# -ge 2 ] || die "--platform needs a value"
		PLATFORMS="$2"
		shift 2
		;;
	-o | --out)
		[ $# -ge 2 ] || die "--out needs a value"
		OUT="$2"
		shift 2
		;;
	-v | --version)
		[ $# -ge 2 ] || die "--version needs a value"
		NEW_VERSION="$2"
		shift 2
		;;
	--bump)
		if [ $# -ge 2 ]; then
			case "$2" in
			patch | minor | major)
				BUMP="$2"
				shift 2
				;;
			*) BUMP=patch; shift ;;
			esac
		else
			BUMP=patch
			shift
		fi
		;;
	--release) PUBLISH=1; shift ;;
	--skip-build) SKIP_BUILD=1; shift ;;
	--skip-vet) SKIP_VET=1; shift ;;
	--no-zip) NO_ZIP=1; shift ;;
	-h | --help) usage; exit 0 ;;
	*) die "unknown option: $1 (try --help)" ;;
	esac
done

[ -z "$BUMP" ] || [ -z "$NEW_VERSION" ] || die "use either --bump or --version, not both"

# Version comes only from mygo.json.
if have python3; then
	VERSION="$(python3 -c 'import json; print(json.load(open("mygo.json", encoding="utf-8"))["version"])')"
else
	VERSION="$(sed -n 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' mygo.json | head -n 1)"
fi
[ -n "$VERSION" ] || die "could not read the version from mygo.json"
OLD_VERSION="$VERSION"

bump_version() {
	local major minor patch
	IFS=. read -r major minor patch <<<"$1"
	case "$2" in
	major) major=$((major + 1)); minor=0; patch=0 ;;
	minor) minor=$((minor + 1)); patch=0 ;;
	patch) patch=$((patch + 1)) ;;
	esac
	printf '%s.%s.%s\n' "$major" "$minor" "$patch"
}

version_gt() {
	python3 - "$1" "$2" <<'PY'
import sys
def parts(v):
    return tuple(int(n) for n in v.split("."))
raise SystemExit(0 if parts(sys.argv[1]) > parts(sys.argv[2]) else 1)
PY
}

# A new version is written before the build so the installer and the
# packaged assets carry it. It is restored if anything fails before the
# version commit is made.
BACKUP=""
COMMITTED=0
cleanup() {
	local code=$?
	trap - EXIT
	if [ -n "$BACKUP" ] && [ "$COMMITTED" -eq 0 ] && [ -f "$BACKUP" ]; then
		cp "$BACKUP" mygo.json
		printf 'package: restored mygo.json version %s\n' "$OLD_VERSION" >&2
	fi
	[ -z "$BACKUP" ] || rm -f "$BACKUP"
	exit "$code"
}
trap cleanup EXIT

if [ -n "$BUMP" ] || [ -n "$NEW_VERSION" ]; then
	have python3 || die "python3 is required to change the version"
	if [ -n "$BUMP" ]; then
		NEW_VERSION="$(bump_version "$VERSION" "$BUMP")"
	fi
	[[ "$NEW_VERSION" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] ||
		die "version must use x.y.z format, got: $NEW_VERSION"
	version_gt "$NEW_VERSION" "$VERSION" ||
		die "$NEW_VERSION is not above the current version $VERSION"
	BACKUP="$(mktemp)"
	cp mygo.json "$BACKUP"
	python3 - "$NEW_VERSION" <<'PY'
import json, re, sys
version = sys.argv[1]
path = "mygo.json"
with open(path, encoding="utf-8") as f:
    text = f.read()
new, n = re.subn(r'("version"\s*:\s*")[^"]*(")', lambda m: m.group(1) + version + m.group(2), text, count=1)
if n != 1 or json.loads(new)["version"] != version:
    raise SystemExit(f"could not set the version in {path}")
with open(path, "w", encoding="utf-8", newline="") as f:
    f.write(new)
PY
	VERSION="$NEW_VERSION"
	echo "==> version $OLD_VERSION -> $VERSION"
fi
TAG="v$VERSION"

# Keep the output folder inside the project and never wipe the project itself.
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"
case "$OUT" in
"$ROOT" | "/" | "") die "refusing to use $OUT as the output directory" ;;
esac
rm -rf "$OUT"
mkdir -p "$OUT"

if [ "$SKIP_VET" -eq 0 ]; then
	echo "==> go vet ./..."
	go vet ./...
fi

if [ "$SKIP_BUILD" -eq 0 ]; then
	echo "==> go tool mygo build -platform $PLATFORMS -o dist"
	go tool mygo build -platform "$PLATFORMS" -o dist
fi

# Updates are signed with MYGO_UPDATER_PRIVATE_KEY or updates.privateKey
# (mygo keygen). Without a key mygo build writes no update manifest for
# Windows or macOS, so installed apps cannot see this release.
if [ -z "${MYGO_UPDATER_PRIVATE_KEY:-}" ] && ! grep -q '"privateKey"' mygo.json 2>/dev/null; then
	printf 'package: note: no update signing key (MYGO_UPDATER_PRIVATE_KEY or updates.privateKey); Windows and macOS update manifests are not produced\n' >&2
fi

sha256_line() {
	local f="$1"
	if have sha256sum; then
		sha256sum "$f"
	elif have shasum; then
		shasum -a 256 "$f"
	elif have python3; then
		python3 - "$f" <<'PY'
import hashlib, sys
h = hashlib.sha256()
with open(sys.argv[1], "rb") as fh:
    for chunk in iter(lambda: fh.read(1 << 20), b""):
        h.update(chunk)
print(f"{h.hexdigest()}  {sys.argv[1]}")
PY
	else
		die "no sha256 tool found (sha256sum, shasum or python3)"
	fi
}

# Windows portable ZIP: reuse the repository's own packager, which leaves
# out the installer and update artifacts.
windows_portable() {
	local dir="$1" arch="$2" name="sparkterm-$VERSION-windows-$arch-portable.zip"
	if [ -f "$dir/$name" ]; then
		cp "$dir/$name" "$OUT/"
		return
	fi
	if have python3; then
		python3 .github/windows-portable.py "$dir" "$arch" >/dev/null
		cp "$dir/$name" "$OUT/"
		return
	fi
	if have powershell.exe || have powershell; then
		local ps staging
		ps="$(command -v powershell.exe || command -v powershell)"
		staging="$(mktemp -d)"
		cp -r "$dir/." "$staging/"
		rm -f "$staging"/.mygo-files "$staging"/sparkterm-setup-*.exe "$staging"/update-windows-*.json "$staging"/install.ps1
		"$ps" -NoProfile -Command "Compress-Archive -Path '$(cygpath -w "$staging")\\*' -DestinationPath '$(cygpath -w "$OUT/$name")' -Force"
		rm -rf "$staging"
		return
	fi
	printf 'package: python3 or PowerShell is needed for the Windows portable ZIP; skipping %s\n' "$name" >&2
}

IFS=',' read -r -a PLAT_LIST <<<"$PLATFORMS"
shopt -s nullglob
for plat in "${PLAT_LIST[@]}"; do
	plat="${plat// /}"
	[ -n "$plat" ] || continue
	os="${plat%%/*}"
	arch="${plat##*/}"
	[ "$os" != "$plat" ] && [ -n "$os" ] && [ -n "$arch" ] || die "bad platform: $plat (want os/arch)"
	dir="dist/$os-$arch"
	[ -d "$dir" ] || die "missing build directory $dir (did the build run?)"
	echo "==> packaging $plat from $dir"
	found=0
	for f in "$dir"/*-setup-*.exe "$dir"/*.tar.gz "$dir"/*.deb "$dir"/*.dmg "$dir"/*-portable.zip "$dir"/install.sh "$dir"/*.delta "$dir"/update-*.json; do
		[ -f "$f" ] || continue
		cp "$f" "$OUT/"
		found=1
	done
	if [ "$os" = "windows" ] && [ "$NO_ZIP" -eq 0 ]; then
		windows_portable "$dir" "$arch"
		found=1
	fi
	[ "$found" -eq 1 ] || printf 'package: no distributable files found for %s in %s\n' "$plat" "$dir" >&2
done

# Checksums of every packaged asset.
(
	cd "$OUT"
	for f in *; do
		[ -f "$f" ] || continue
		[ "$f" = "SHA256SUMS" ] && continue
		sha256_line "$f"
	done >SHA256SUMS
)

echo
echo "==> packaged $TAG into $OUT"
ls -lh "$OUT"

# Commit the version bump alone, leaving unrelated changes as they are.
if [ "$VERSION" != "$OLD_VERSION" ]; then
	echo "==> committing version bump $TAG"
	git commit --only -m "chore(release): bump version to $VERSION" -- mygo.json
	COMMITTED=1
fi

push_branch() {
	local branch
	branch="$(git branch --show-current)"
	[ -n "$branch" ] || die "cannot push from a detached HEAD"
	echo "==> git push origin $branch"
	git push origin "$branch"
}

publish_release() {
	local token="${GITHUB_TOKEN:-${GH_TOKEN:-}}"
	if [ -z "$token" ]; then
		token="$(printf 'protocol=https\nhost=github.com\n\n' | git credential fill 2>/dev/null | sed -n 's/^password=//p' | tr -d '\r')"
	fi
	[ -n "$token" ] || die "no GitHub token: set GITHUB_TOKEN or sign in with git for github.com"
	have curl || die "curl is required to publish a release"
	have python3 || die "python3 is required to publish a release"

	local url repo
	url="$(git remote get-url origin 2>/dev/null || true)"
	case "$url" in
	https://github.com/*) repo="${url#https://github.com/}" ;;
	git@github.com:*) repo="${url#git@github.com:}" ;;
	ssh://git@github.com/*) repo="${url#ssh://git@github.com/}" ;;
	*) die "cannot parse a GitHub repository from origin: ${url:-<none>}" ;;
	esac
	repo="${repo%.git}"
	local api="https://api.github.com/repos/$repo"
	local auth="Authorization: Bearer $token"

	local notes payload resp id
	notes="$(git log --pretty=format:'- %s' -12)"
	payload="$(TAG="$TAG" VERSION="$VERSION" NOTES="$notes" python3 - <<'PY'
import json, os
tag, version, notes = os.environ["TAG"], os.environ["VERSION"], os.environ.get("NOTES", "")
body = f"SparkTerm {tag} — automated package build."
if notes:
    body += "\n\n### Changes\n\n" + notes + "\n"
print(json.dumps({
    "tag_name": tag,
    "name": f"SparkTerm {version}",
    "body": body,
    "draft": False,
    "prerelease": False,
}, ensure_ascii=False))
PY
)"
	resp="$(curl -sS -H "$auth" -H "Accept: application/vnd.github+json" "$api/releases/tags/$TAG" || true)"
	id="$(printf '%s' "$resp" | python3 -c 'import json,sys
try: print(json.load(sys.stdin).get("id", ""))
except Exception: print("")')"
	if [ -z "$id" ]; then
		echo "==> creating GitHub release $TAG in $repo"
		resp="$(curl -sS -X POST -H "$auth" -H "Accept: application/vnd.github+json" \
			-H "Content-Type: application/json" -d "$payload" "$api/releases")"
		id="$(printf '%s' "$resp" | python3 -c 'import json,sys
try: print(json.load(sys.stdin).get("id", ""))
except Exception: print("")')"
		[ -n "$id" ] || die "could not create the release: $resp"
	else
		echo "==> updating existing GitHub release $TAG in $repo"
		# Replace assets with the same name.
		local assets
		assets="$(curl -sS -H "$auth" -H "Accept: application/vnd.github+json" "$api/releases/$id/assets")"
		while IFS=$'\t' read -r aid aname; do
			[ -n "$aid" ] || continue
			if [ -f "$OUT/$aname" ]; then
				curl -sS -X DELETE -H "$auth" -H "Accept: application/vnd.github+json" \
					"$api/releases/assets/$aid" >/dev/null
			fi
		done <<<"$(printf '%s' "$assets" | python3 -c 'import json,sys
for a in json.load(sys.stdin):
    print(a["id"], a["name"], sep="\t")')"
	fi

	local f name out
	for f in "$OUT"/*; do
		[ -f "$f" ] || continue
		name="$(basename "$f")"
		echo "==> uploading $name"
		out="$(curl -sS -X POST -H "$auth" -H "Accept: application/vnd.github+json" \
			-H "Content-Type: application/octet-stream" --data-binary @"$f" \
			"https://uploads.github.com/repos/$repo/releases/$id/assets?name=$name")"
		printf '%s' "$out" | python3 -c 'import json,sys
try:
    d = json.load(sys.stdin)
    if "id" not in d:
        raise SystemExit(d.get("message", "upload failed"))
except SystemExit:
    raise
except Exception as e:
    raise SystemExit(str(e))' || die "failed to upload $name"
	done
	echo "==> published https://github.com/$repo/releases/tag/$TAG"
}

if [ "$VERSION" != "$OLD_VERSION" ] || [ "$PUBLISH" -eq 1 ]; then
	push_branch
fi
if [ "$PUBLISH" -eq 1 ]; then
	publish_release
fi
