#!/usr/bin/env bash
# Builds the release archives of HL Graffiti into dist/.
#
#   ./build.sh [version]
#
# Needs Go and zip. The version defaults to the one in internal/version.
set -euo pipefail
cd "$(dirname "$0")"

version="${1:-$(sed -n 's/^var Version = "\(.*\)"$/\1/p' internal/version/version.go)}"
version="${version#v}"
ldflags="-s -w -X hlgraffiti/internal/version.Version=$version"
command -v zip >/dev/null || { echo "zip is needed" >&2; exit 1; }

go run ./tools/genres -version "$version"
rm -rf dist
mkdir -p dist

build() {
	local os=$1 arch=$2
	local name="HLGraffiti-$version-$os-$arch" app=hlgraffiti ext="" gui=""
	if [ "$os" = windows ]; then
		app=HLGraffiti ext=.exe gui="-H windowsgui"
	fi
	local out="dist/$name"
	mkdir -p "$out"
	GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "$ldflags $gui" -o "$out/$app$ext" ./cmd/hlgraffiti
	GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "$ldflags" -o "$out/hlgraffiti-cli$ext" ./cmd/hlgraffiti-cli
	cp README.md LICENSE "$out/"
	if [ "$os" = linux ]; then
		tar -C dist -czf "dist/$name.tar.gz" "$name"
	else
		(cd dist && zip -qr "$name.zip" "$name")
	fi
	rm -rf "$out"
	echo "dist/$name"
}

build windows amd64
build windows 386
build windows arm64
build linux amd64
build linux arm64
build darwin amd64
build darwin arm64

cd dist
if command -v sha256sum >/dev/null; then
	sha256sum -- *.zip *.tar.gz >SHA256SUMS.txt
else
	shasum -a 256 -- *.zip *.tar.gz >SHA256SUMS.txt
fi
echo "dist/SHA256SUMS.txt"
