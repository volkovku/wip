#!/usr/bin/env bash
# Prepare the Linux amd64 release payload before running go build.
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp LC_ALL=C
cd "$(dirname "$0")/.."
dest=internal/server/libre/assets
work=$(mktemp -d /var/tmp/wip-libre.XXXXXX)
trap 'rm -rf -- "$work"' EXIT
cache=${WIP_ASSET_CACHE:-"$work/downloads"}
root="$work/runtime"
mkdir -p "$cache" "$root"/{engine,models,lib,licenses}
while read -r hash url; do
    file="$cache/$hash"
    if [[ ! -f $file ]]; then
        curl --fail --silent --show-error --location --proto '=https' --retry 3 \
            --max-time 600 -o "$work/download" "$url"
        echo "$hash  $work/download" | sha256sum --check --quiet
        mv "$work/download" "$file"
    fi
    echo "$hash  $file" | sha256sum --check --quiet
    case "${url##*/}" in
        cpython-*.tar.gz)
            tar -xzf "$file" -C "$root" --exclude='*/site-packages' \
                python/bin/python3.12 python/lib/libpython3.12.so.1.0 python/lib/python3.12 ;;
        libretranslate-*.whl)
            # Use the language engine directly. Its web server, file importers
            # and command entry points aren't part of the private worker.
            unzip -oq "$file" 'libretranslate/language.py' 'libretranslate/detect.py' \
                '*.dist-info/*' -d "$root/engine" ;;
        *.whl) unzip -oq "$file" -d "$root/engine" ;;
        langdetect-*.tar.gz)
            tar -xzf "$file" -C "$root/engine" --strip-components=1 --wildcards \
                '*/langdetect/*' '*/LICENSE*' ;;
        *.argosmodel) unzip -oq "$file" -d "$root/models" -x '*/stanza/*' ;;
        *.onnx)
            lang=${url##*/}
            model=("$root"/models/translate-"${lang%.onnx}"_*)
            mkdir -p "$model/minisbd"
            cp "$file" "$model/minisbd/$lang" ;;
        *.deb)
            ar p "$file" data.tar.xz | tar -xJf - -C "$work" ;;
        LICENSE)
            project=${url%/*/*}
            cp "$file" "$root/licenses/${project##*/}" ;;
        *) echo "Unexpected artifact $url" >&2; exit 1 ;;
    esac
done < scripts/libretranslate.lock

for name in libz.so.1 libstdc++.so.6 libgcc_s.so.1; do
    cp -L "$work/usr/lib/x86_64-linux-gnu/$name" "$root/lib/$name"
done
for name in gcc-14-base zlib1g; do
    cp "$work/usr/share/doc/$name/copyright" "$root/licenses/$name"
done
# Only regular files. Do not copy build paths, symlinks or host timestamps.
(cd "$root" && find . -type f -printf '%P\0' | sort -z |
    tar --null --no-recursion --hard-dereference --owner=0 --group=0 \
        --mode=0644 --mtime=@0 -cf - -T - | gzip -n -1 > "$work/runtime.tar.gz")
mv "$work/runtime.tar.gz" "$dest/runtime.tar.gz"
sha256sum "$dest/runtime.tar.gz"
