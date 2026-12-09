#!/usr/bin/env bash
# Developer/CI tool (make deps): download the pinned envtest binaries
# (kube-apiserver, etcd, kubectl) for the Linux builder and check their sha512
# against the value pinned in the Makefile, which is the value published in
# kubernetes-sigs/controller-tools envtest-releases.yaml.
set -euo pipefail
version=$1 arch=$2 want=$3 dir=$4
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && "$arch" =~ ^(amd64|arm64)$ && "$want" =~ ^[0-9a-f]{128}$ ]] ||
  { echo "envtest-assets: bad arguments" >&2; exit 1; }
if [[ -x "$dir/kube-apiserver" && -x "$dir/etcd" && -f "$dir/.sha512" && "$(cat "$dir/.sha512")" == "$want" ]]; then
  echo "envtest $version linux/$arch: present"
  exit 0
fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
url="https://github.com/kubernetes-sigs/controller-tools/releases/download/envtest-v$version/envtest-v$version-linux-$arch.tar.gz"
curl -fsSL --max-time 600 -o "$tmp/envtest.tgz" "$url"
if command -v sha512sum >/dev/null; then
  got=$(sha512sum "$tmp/envtest.tgz" | cut -d' ' -f1)
else
  got=$(shasum -a 512 "$tmp/envtest.tgz" | cut -d' ' -f1)
fi
[[ "$got" == "$want" ]] || { echo "envtest-assets: sha512 mismatch for $url" >&2; exit 1; }
tar -xzf "$tmp/envtest.tgz" -C "$tmp"
rm -rf "$dir"
mkdir -p "$dir"
for bin in kube-apiserver etcd kubectl; do
  install -m 0755 "$tmp/controller-tools/envtest/$bin" "$dir/$bin"
done
printf '%s\n' "$want" > "$dir/.sha512"
echo "envtest $version linux/$arch: installed"
