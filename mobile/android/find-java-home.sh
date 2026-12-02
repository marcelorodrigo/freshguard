#!/bin/sh
# Prints a JDK home the Android build can use, or nothing at all.
#
# AGP 9 compiles with a JDK in 17-25, and the Gradle wrapper needs JAVA_HOME
# *before* Gradle can read any project setting, so `org.gradle.java.home` alone
# is not enough. `make android` therefore asks this script and exports the
# answer, which removes the per-shell export and the guesswork: an unacceptable
# default JDK is skipped instead of producing a Gradle error nobody can read.
#
# Order: GRADLE_JAVA_HOME, then JAVA_HOME, then the JDKs a laptop tends to have.
# Tested by find-java-home.test.sh.
set -u

MIN=17
MAX=25

usable() {
  home="$1"
  [ -n "$home" ] && [ -x "$home/bin/java" ] || return 1

  # Matched anywhere in the output, not on the first line: a launcher with
  # JDK_JAVA_OPTIONS set prints a "Picked up" reminder before the version.
  version="$("$home/bin/java" -version 2>&1 |
    sed -n 's/.*version "\([0-9][0-9]*\).*/\1/p' | head -1)"
  [ -n "$version" ] || return 1

  [ "$version" -ge "$MIN" ] && [ "$version" -le "$MAX" ]
}

try() {
  if usable "${1:-}"; then
    printf '%s\n' "$1"
    exit 0
  fi
  return 0
}

try "${GRADLE_JAVA_HOME:-}"
try "${JAVA_HOME:-}"

# sdkman's candidates, then the JVM bundles macOS registers. Either may be
# absent; a candidate at .../Contents/Home is the macOS bundle shape.
# FRESHGUARD_JAVA_ROOTS overrides the search path, which is how the table test
# exercises this without depending on what the machine happens to have.
roots="${FRESHGUARD_JAVA_ROOTS:-${HOME:-}/.sdkman/candidates/java:/Library/Java/JavaVirtualMachines}"

old_ifs="$IFS"
IFS=:
for root in $roots; do
  IFS="$old_ifs"
  [ -d "$root" ] || continue
  for candidate in "$root"/*; do
    [ -d "$candidate" ] || continue
    if [ -d "$candidate/Contents/Home" ]; then
      try "$candidate/Contents/Home"
    else
      try "$candidate"
    fi
  done
  IFS=:
done
IFS="$old_ifs"

# Nothing acceptable: print nothing, so Gradle falls back to its own default and
# fails with its own message.
exit 0
