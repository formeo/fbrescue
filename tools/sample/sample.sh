#!/usr/bin/env bash
# Rebuilds the synthetic case behind the sample recovery report
# (docs/sample-report.md): the corpus shop database on Firebird 5.0 with one
# 64 KB block zeroed, as a failing disk or an interrupted copy would leave it.
# It runs the engine's own tools on separate copies first, then fbrescue,
# and compares what fbrescue exported with the export of the intact database.
#
# Usage: tools/sample/sample.sh <corpus dir> [output dir]   (default: sample)
# Needs the corpus (tools/mkcorpus/mkcorpus.sh) and fbrescue in PATH, or its
# path in $FBRESCUE.
set -uo pipefail

CORPUS=$(cd "$1" && pwd)
OUT=$(mkdir -p "${2:-sample}" && cd "${2:-sample}" && pwd)
FBRESCUE=${FBRESCUE:-fbrescue}
HERE=$(cd "$(dirname "$0")" && pwd)
FB="$HERE/../mkcorpus/fb.sh 50"
KIND="zeroed 64 KB block" SEED=0

cd "$OUT"
rm -rf rescued intact
(cd "$HERE/../.." && go run ./tools/sample "$CORPUS/fb50/shop.fdb" "$OUT/damaged.fdb" "$KIND" "$SEED") || exit 1
sha256sum damaged.fdb > damaged.sha256

# The engine's tools, each on its own copy: gfix -v can change the file.
cp damaged.fdb gfix-copy.fdb && $FB gfix -v -full gfix-copy.fdb > gfix.txt 2>&1
cp damaged.fdb gbak-copy.fdb && $FB gbak -b -g -v gbak-copy.fdb backup.fbk > gbak.txt 2>&1
echo "gbak exit status $?" >> gbak.txt
rm -f gfix-copy.fdb gbak-copy.fdb backup.fbk

"$FBRESCUE" info damaged.fdb > info.txt 2>&1
"$FBRESCUE" scan damaged.fdb > scan.txt 2>&1
"$FBRESCUE" export damaged.fdb --out rescued > export.txt 2>&1
echo "export exit status $?" >> export.txt
"$FBRESCUE" export "$CORPUS/fb50/shop.fdb" --out intact > /dev/null 2>&1

{
  echo "source unchanged: $(sha256sum -c damaged.sha256 --quiet && echo yes)"
  for t in CUSTOMERS ORDERS ITEMS; do
    echo "$t: $(($(wc -l < intact/$t.csv) - 1)) rows in the intact database," \
      "$(($(wc -l < rescued/$t.csv) - 1)) exported," \
      "$(($(comm -12 <(tail -n +2 intact/$t.csv | sort) <(tail -n +2 rescued/$t.csv | sort) | wc -l))) identical"
  done
  echo "$(wc -l < rescued/_errors.jsonl) entries in _errors.jsonl"
} | tee compare.txt
