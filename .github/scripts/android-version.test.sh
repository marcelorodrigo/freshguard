#!/bin/sh
# Table test for android-version.sh.
#
# The mapping has three properties worth pinning, none of which an APK build
# would reveal: it is total over the accepted tags (a wrong code withholds
# updates forever), injective (two tags sharing a code means one version is
# never offered), and increasing (the updater only installs a strictly greater
# code). Run by CI and by `make android-version`.
set -eu

script="$(dirname "$0")/android-version.sh"
failures=0
checked=0

fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}

expect() {
  tag="$1"
  want="$2"
  checked=$((checked + 1))

  if ! got="$(sh "$script" "$tag" 2>/dev/null)"; then
    fail "'${tag}' was refused, want '${want}'"
    return
  fi
  [ "$got" = "$want" ] || fail "'${tag}' -> '${got}', want '${want}'"
}

reject() {
  tag="$1"
  checked=$((checked + 1))

  if out="$(sh "$script" "$tag" 2>&1)"; then
    fail "'${tag}' was accepted as '${out}', want a refusal"
  fi
}

before() {
  lower="$1"
  higher="$2"
  checked=$((checked + 1))

  low_code="$(sh "$script" "$lower" | cut -d' ' -f2)"
  high_code="$(sh "$script" "$higher" | cut -d' ' -f2)"
  [ "$low_code" -lt "$high_code" ] ||
    fail "'${lower}' (code ${low_code}) does not precede '${higher}' (code ${high_code})"
}

# The ordinary shapes.
expect android-v0.0.1 "0.0.1 1"
expect android-v0.0.2 "0.0.2 2"
expect android-v0.1.0 "0.1.0 100"
expect android-v0.2.1 "0.2.1 201"
expect android-v1.0.0 "1.0.0 10000"
expect android-v1.3.0 "1.3.0 10300"
expect android-v1.2.99 "1.2.99 10299"
expect android-v10.20.30 "10.20.30 102030"

# Strictly increasing across every boundary the encoding can collide on.
before android-v1.2.99 android-v1.3.0
before android-v1.2.3 android-v1.2.4
before android-v1.9.9 android-v2.0.0
before android-v0.0.1 android-v0.0.2

# The major is bounded before the multiplication: a wrapped code would otherwise
# come out negative and slip past the upper-bound guard. 210000 is the last major
# that fits (210000*10000 = 2.1e9); anything above it is refused, however long.
expect android-v210000.0.0 "210000.0.0 2100000000"
expect android-v209999.99.99 "209999.99.99 2099999999"
reject android-v210001.0.0
reject android-v1000000000000000.0.0
reject android-v99999999999999999999.0.0

# Refusals: the collision the regex exists to prevent, and shapes that are not tags.
reject android-v1.2.100
reject android-v1.100.0
reject android-v1.2.1000
reject android-v01.2.3
reject android-v1.02.3
reject android-v1.2
reject android-v1
reject android-v
reject v1.2.3
reject 1.2.3
reject android-v1.2.3-rc1
reject android-v1.2.3.4
reject android-1.2.3
reject ""

if [ "$failures" -ne 0 ]; then
  echo "android-version: ${failures} of ${checked} checks failed" >&2
  exit 1
fi

echo "android-version: ${checked} checks passed"
