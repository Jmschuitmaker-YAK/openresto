#!/usr/bin/env bash
# Install an exact reviewed release asset, not a mutable action or image tag.
set -euo pipefail
case "${1:-}" in
  osv)
    url="https://github.com/google/osv-scanner/releases/download/v2.7.1/osv-scanner_linux_amd64"
    sha="fb7dab19a8bd9bbe5c3189f09d4b7ee1820c9553a23bac202648a56efd2f6ee8"
    name=osv-scanner
    ;;
  trivy)
    url="https://github.com/aquasecurity/trivy/releases/download/v0.77.0/trivy_0.77.0_Linux-64bit.tar.gz"
    sha="c9504e6ff8184b91e8e7266c84ad8538f76347f1e5488e07cb083855883cd9a6"
    name=trivy
    ;;
  *) echo "Usage: $0 osv|trivy" >&2; exit 2 ;;
esac
test "$(uname -m)" = x86_64
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
curl --fail --silent --show-error --location --retry 3 --proto '=https' "$url" -o "$tmp/asset"
printf '%s  %s\n' "$sha" "$tmp/asset" | sha256sum --check
if [[ "$name" == trivy ]]; then
  tar -xzf "$tmp/asset" -C "$tmp" trivy
else
  mv "$tmp/asset" "$tmp/$name"
fi
mkdir -p "$HOME/.local/bin"
install -m 0755 "$tmp/$name" "$HOME/.local/bin/$name"
"$HOME/.local/bin/$name" --version
