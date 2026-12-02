#!/usr/bin/env bash
#
# Fetch the prebuilt WebGPU native artifacts that the vendored
# github.com/oliverbestmann/webgpu module needs, but that `go mod vendor`
# cannot copy because they are not Go packages:
#
#   * headers: the module ships them as wgpu/lib/<system>/<arch>/*.h
#   * libraries: they live on per-system git branches (libs-linux, libs-darwin,
#     libs-windows) as libs-<system>/<arch>/libwgpu_native.a (or wgpu_native.lib)
#
# Both are copied under vendor/ so the cgo ${SRCDIR} flags in the bindings
# (-I.../wgpu/lib/<system>/<arch> and -L.../libs-<system>/<arch>) resolve.
# Re-running `go mod vendor` deletes them, so run this again after.
#
# Usage:
#   scripts/fetch-wgpu-libs.sh            fetch for the host GOOS
#   scripts/fetch-wgpu-libs.sh --all      fetch linux, darwin and windows
#   scripts/fetch-wgpu-libs.sh --force    re-download even when already present
#   WGPU_LIBS_REF=<sha> scripts/...      escape hatch for deliberate upgrades
#
# Each branch tip is verified against pinned_ref() and every library
# against the sha256 manifest in WGPU_LIBS_SHA256, so CI fetches a fixed,
# checksummed commit or fails loudly. To upgrade: resolve the new heads
# with `git ls-remote https://github.com/oliverbestmann/webgpu
# 'refs/heads/libs-*'`, test with WGPU_LIBS_REF=<new tip sha> ... --force,
# then bake the SHAs into pinned_ref() and refresh WGPU_LIBS_SHA256 from
# the downloaded files:
#   sha256sum vendor/github.com/oliverbestmann/webgpu/libs-*/*/*.a \
#             vendor/github.com/oliverbestmann/webgpu/libs-*/*/*.lib
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VENDOR="$ROOT/vendor/github.com/oliverbestmann/webgpu"
MODULE="github.com/oliverbestmann/webgpu"
REPO="https://github.com/oliverbestmann/webgpu"

# Heads of the libs-<system> branches, resolved via
#   git ls-remote https://github.com/oliverbestmann/webgpu refs/heads/libs-<system>
# on 2026-11-19. Keep in sync with the WGPU_LIBS_SHA256 manifest below.
pinned_ref() {
	case "$1" in
	linux) echo "823eab7d2391ddd2bd5df0897f6c5fecf639a1c5" ;;
	darwin) echo "f12e930cb707b49085444b6a9b7ca6991d2ed81f" ;;
	windows) echo "e4fd7225cf83ef9241eac9dc5f2ea307da759001" ;;
	*) return 1 ;;
	esac
}

# sha256 of each library file on the pinned branch heads, as
# <system>/<arch>/<file>=<sha256>. Only the entries of the system being
# fetched are checked. Regenerate when re-pinning (see header comment).
WGPU_LIBS_SHA256="
linux/amd64/libwgpu_native.a=7388850911bdd310ef7fde44a307b2b943a07fcb4542722c44b5e20a6ad50c43
linux/arm64/libwgpu_native.a=cdedc306fe06cd2f4dcf7bb7002c88ce1ea511d877c16c33912407bdb424520a
darwin/amd64/libwgpu_native.a=9c4c770540f85fb50c373792623a5ac8c6c6c53d6df30a6b04b65f37e990fb50
darwin/arm64/libwgpu_native.a=e39fcc3363351cf217424a787c73f4614e9cfacbe3fe433acdc725bd24ea424b
windows/386/wgpu_native.lib=c89785cf56b71c7f1e9de4cb0794d0701f24febf699d8352e8878c1cc1fdc078
windows/amd64/libwgpu_native.a=021b31f921da4f55613e3494e4029c8358144299b0b4104831d6ff39e9d6d333
windows/arm64/wgpu_native.lib=0df193b32def3bb7b4ff7a84f4bde7075e3d68d02c489b4ae6fc756a89daa272
"

FORCE=0
ALL=0
for arg in "$@"; do
	case "$arg" in
	--all) ALL=1 ;;
	--force) FORCE=1 ;;
	*)
		echo "unknown argument: $arg" >&2
		exit 2
		;;
	esac
done

if [ ! -d "$VENDOR" ]; then
	echo "error: $VENDOR not found; run 'go mod vendor' first" >&2
	exit 1
fi

# The headers live in the module source, so make sure it is downloaded and then
# ask Go where it landed. -mod=mod is required because the main module vendors
# its dependencies.
go mod download "$MODULE"
# tr keeps the path usable under Git Bash on Windows, where go prints backslashes
MODDIR="$(go list -m -mod=mod -f '{{.Dir}}' "$MODULE" | tr '\\' '/')"
if [ -z "$MODDIR" ] || [ ! -d "$MODDIR" ]; then
	echo "error: could not locate $MODULE in the module cache" >&2
	exit 1
fi

if [ "$ALL" -eq 1 ]; then
	systems="linux darwin windows"
else
	case "$(go env GOOS)" in
	linux | darwin | windows) systems="$(go env GOOS)" ;;
	*)
		echo "no WebGPU native libraries needed for GOOS=$(go env GOOS)"
		exit 0
		;;
	esac
fi

copy_headers() {
	system="$1"
	[ -d "$MODDIR/wgpu/lib/$system" ] || return 0
	mkdir -p "$VENDOR/wgpu/lib/$system"
	# module cache files are read-only, so make any previous copy writable first
	chmod -R u+w "$VENDOR/wgpu/lib/$system" 2>/dev/null || true
	cp -Rf "$MODDIR/wgpu/lib/$system"/. "$VENDOR/wgpu/lib/$system"/
	chmod -R u+w "$VENDOR/wgpu/lib/$system" 2>/dev/null || true
	echo "headers: $system"
}

has_libs() {
	find "$VENDOR/libs-$1" -maxdepth 2 \( -name '*.a' -o -name '*.lib' \) 2>/dev/null | grep -q .
}

sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1 # macOS ships shasum, not sha256sum
	fi
}

# Integrity check for one system's copied libraries: every arch directory
# must contain a non-empty .a/.lib, and — unless WGPU_LIBS_REF is set (a
# deliberate upgrade test) — every manifest entry for the system must match.
verify_libs() {
	system="$1"
	for archdir in "$VENDOR/libs-$system"/*/; do
		[ -d "$archdir" ] || continue
		found=0
		for f in "$archdir"*.a "$archdir"*.lib; do
			if [ -s "$f" ]; then
				found=1
				break
			fi
		done
		if [ "$found" -eq 0 ]; then
			echo "error: $archdir contains no non-empty .a/.lib file" >&2
			return 1
		fi
	done

	if [ -n "${WGPU_LIBS_REF:-}" ]; then
		return 0 # deliberate upgrade: new artifacts legitimately differ
	fi

	while read -r entry; do
		case "$entry" in
		"$system"/*) ;;
		*) continue ;;
		esac
		file="$VENDOR/libs-${entry%%=*}"
		want="${entry##*=}"
		if [ ! -s "$file" ]; then
			echo "error: missing or empty $file" >&2
			return 1
		fi
		got="$(sha256_of "$file")"
		if [ "$got" != "$want" ]; then
			echo "error: sha256 mismatch for $file" >&2
			echo "       expected $want" >&2
			echo "       got      $got" >&2
			echo "       stale download: re-run with --force; if upstream moved, re-pin (see header)" >&2
			return 1
		fi
	done <<EOF
$WGPU_LIBS_SHA256
EOF
}

copy_libs() {
	system="$1"
	if [ "$FORCE" -eq 0 ] && has_libs "$system"; then
		if verify_libs "$system" 2>/dev/null; then
			echo "libs: $system (already present)"
			return 0
		fi
		echo "libs: $system present but does not match the pinned sha256, re-fetching"
	fi

	tmp="$(mktemp -d)"
	# shellcheck disable=SC2064
	trap "rm -rf '$tmp'" RETURN
	if ! git -c core.autocrlf=false clone --depth 1 --branch "libs-$system" --single-branch "$REPO" "$tmp/repo" >/dev/null 2>&1; then
		echo "error: cloning libs-$system from $REPO failed" >&2
		return 1
	fi

	# Reproducibility: the branch tip must match the pin (or the
	# WGPU_LIBS_REF override); a mismatch means upstream moved.
	expected="${WGPU_LIBS_REF:-}"
	if [ -z "$expected" ]; then
		expected="$(pinned_ref "$system")"
	fi
	actual="$(git -C "$tmp/repo" rev-parse HEAD)"
	if [ "$actual" != "$expected" ]; then
		echo "error: libs-$system branch head is $actual, expected $expected" >&2
		echo "       upstream moved or the pin is stale; see the header comment" >&2
		return 1
	fi

	mkdir -p "$VENDOR/libs-$system"
	for arch in "$tmp/repo/libs-$system"/*/; do
		[ -d "$arch" ] || continue
		name="$(basename "$arch")"
		mkdir -p "$VENDOR/libs-$system/$name"
		chmod -R u+w "$VENDOR/libs-$system/$name" 2>/dev/null || true
		cp -Rf "$arch". "$VENDOR/libs-$system/$name"/
	done
	verify_libs "$system"
	echo "libs: $system (pinned at ${actual:0:12})"
}

for system in $systems; do
	copy_headers "$system"
	copy_libs "$system"
done

echo "WebGPU native libraries are ready"
