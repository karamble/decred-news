#!/usr/bin/env bash
# cover.sh puts the Journal's cover overlay - the Decred logo tile and the
# white "DECRED JOURNAL / <month>" box, as on the 2023 covers - on a
# background image and writes the 768x384 cover as a size-optimised WebP.
#
#   tools/cover/cover.sh background.png "January 2024" img/202401.01.768.webp
#
# Needs ImageMagick 7 (magick), rsvg-convert and the Noto Sans Bold font.
set -euo pipefail
[ $# -eq 3 ] || { echo "usage: $0 background label out.webp" >&2; exit 2; }
bg=$1 label=$2 out=$3
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Drawn at twice the size, then scaled down for crisp edges and text.
magick "$bg" -resize 1536x768^ -gravity center -extent 1536x768 "$tmp/bg.png"
rsvg-convert -w 116 -h 97 "$here/decred-mark-white.svg" -o "$tmp/mark.png"
magick -size 166x166 xc:'#204dec' "$tmp/mark.png" -gravity center -composite "$tmp/tile.png"
magick -size 568x164 xc:white \
  -font 'Noto-Sans-Bold' -fill '#2f62e6' -pointsize 57 -gravity northwest -annotate +34+18 'DECRED JOURNAL' \
  -fill '#111111' -annotate +34+88 "$label" \
  -bordercolor '#25c142' -border 5 "$tmp/box.png"
magick "$tmp/bg.png" \
  "$tmp/tile.png" -geometry +160+56 -composite \
  "$tmp/box.png" -geometry +362+136 -composite \
  -resize 768x384 -strip -quality 80 -define webp:method=6 "$out"
echo "$out"
