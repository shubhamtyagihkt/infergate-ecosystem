#!/bin/sh
# Downloads the infergate launcher for macOS or Linux, verifies it and runs it.
# Arguments are passed on to the launcher.
set -eu
base=https://github.com/shubhamtyagihkt/infergate-ecosystem/releases/latest/download
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) echo "unsupported processor: $(uname -m)" >&2 && exit 1 ;;
esac
asset=infergate_${os}_${arch}
curl -fsSL -o "$asset" "$base/$asset"
want=$(curl -fsSL "$base/SHA256SUMS" | awk -v a="$asset" '$2 == a { print $1 }')
if command -v sha256sum >/dev/null; then got=$(sha256sum "$asset"); else got=$(shasum -a 256 "$asset"); fi
if [ -z "$want" ] || [ "${got%% *}" != "$want" ]; then
	rm -f "$asset"
	echo "checksum mismatch for $asset" >&2
	exit 1
fi
mv "$asset" infergate
chmod +x infergate
exec ./infergate "$@"
