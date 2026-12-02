#!/bin/sh
# Maps an `android-vX.Y.Z` tag to the two numbers the APK is stamped with.
#
#   versionName = X.Y.Z
#   versionCode = X*10000 + Y*100 + Z
#
# Minor and patch are bounded to 0-99 so that mapping stays one-to-one: `1.2.100`
# and `1.3.0` would otherwise both be code 10300, and the newer tag would never
# be offered as an update. A tag outside the pattern is refused rather than
# guessed at, because a wrong code silently withholds updates forever.
#
# Prints "<versionName> <versionCode>" on one line. Tested by
# android-version.test.sh, which CI runs; see `make android-version`.
set -eu

tag="${1:-}"
pattern='^android-v(0|[1-9][0-9]*)\.(0|[1-9]|[1-9][0-9])\.(0|[1-9]|[1-9][0-9])$'

if ! printf '%s\n' "$tag" | grep -Eq "$pattern"; then
  echo "android-version: not an android-vX.Y.Z tag (minor and patch are 0-99): '${tag}'" >&2
  exit 1
fi

version="${tag#android-v}"
major="${version%%.*}"
rest="${version#*.}"
minor="${rest%%.*}"
patch="${rest#*.}"

# Bound the major before multiplying. Shell arithmetic wraps at the machine word
# size, and a wrapped code can come out negative — which would sail through the
# upper-bound guard below. 210000 is the largest major that can fit the limit at
# all (210000*10000 = 2.1e9); the guard below still rejects the minor and patch
# that would push its code over.
if [ "${#major}" -gt 6 ] || [ "$major" -gt 210000 ]; then
  echo "android-version: major above 210000 cannot fit an Android versionCode: '${tag}'" >&2
  exit 1
fi

code=$((major * 10000 + minor * 100 + patch))

# Android's versionCode is a signed 32-bit int, and Google Play caps it lower
# still; refusing above 2.1e9 keeps the tag from producing a code the platform
# cannot hold.
if [ "$code" -gt 2100000000 ]; then
  echo "android-version: versionCode ${code} does not fit in an Android versionCode: '${tag}'" >&2
  exit 1
fi

printf '%s %s\n' "$version" "$code"
