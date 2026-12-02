#!/bin/sh
# Table test for find-java-home.sh: it must pick an acceptable JDK, prefer the
# explicit variables, and stay silent rather than guessing.
#
# The search path is overridden through FRESHGUARD_JAVA_ROOTS so the test does
# not depend on the JDKs the machine happens to have.
set -u

script="$(dirname "$0")/find-java-home.sh"
fixtures="$(mktemp -d)"
trap 'rm -rf "$fixtures"' EXIT

failures=0
checked=0

fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}

# A stub JDK whose `java -version` reports <version>.
#
# Written with echo and double quotes on purpose: printf escapes such as \x27
# are bash extensions, and /bin/sh is dash on the CI runner, where they left a
# stub that printed no version at all.
fake_jdk() {
  home="$fixtures/$1"
  mkdir -p "$home/bin"
  {
    echo '#!/bin/sh'
    # A real launcher announces JDK_JAVA_OPTIONS before the version line.
    echo '[ -n "${JDK_JAVA_OPTIONS:-}" ] && echo "NOTE: Picked up JDK_JAVA_OPTIONS: $JDK_JAVA_OPTIONS" >&2'
    echo "echo 'openjdk version \"$2\" 2026-01-01' >&2"
  } > "$home/bin/java"
  chmod +x "$home/bin/java"
}

fake_jdk jdk19 19.0.2
fake_jdk jdk21 21.0.5
fake_jdk jdk26 26.0.1
fake_jdk jdkweird unknown
mkdir -p "$fixtures/empty"

nineteen="$fixtures/jdk19"
twentyone="$fixtures/jdk21"
newer="$fixtures/jdk26"
bogus="$fixtures/jdkweird"

expect() {
  want="$1"
  roots="$2"
  shift 2
  checked=$((checked + 1))

  got="$(env -u GRADLE_JAVA_HOME -u JAVA_HOME FRESHGUARD_JAVA_ROOTS="$roots" "$@" sh "$script")"
  [ "$got" = "$want" ] || fail "roots=${roots:-none} $*: want '${want}', got '${got}'"
}

# Nothing anywhere: say nothing, so Gradle fails with its own message.
expect "" "$fixtures/empty"

# The explicit variables win, GRADLE_JAVA_HOME first.
expect "$twentyone" "$fixtures" GRADLE_JAVA_HOME="$twentyone" JAVA_HOME="$nineteen"
expect "$nineteen" "$fixtures" JAVA_HOME="$nineteen"

# A JDK_JAVA_OPTIONS reminder comes first on a real launcher; the version line
# after it is still read, so the explicit choice is not quietly thrown away.
expect "$twentyone" "$fixtures" JAVA_HOME="$twentyone" JDK_JAVA_OPTIONS=-Xmx1g

# No explicit choice: the first usable candidate in the search path.
expect "$nineteen" "$fixtures"

# An unusable explicit JDK falls through instead of being used.
expect "$nineteen" "$fixtures" GRADLE_JAVA_HOME="$newer"
expect "$nineteen" "$fixtures" GRADLE_JAVA_HOME="$bogus" JAVA_HOME="$newer"

if [ "$failures" -ne 0 ]; then
  echo "find-java-home: ${failures} of ${checked} checks failed" >&2
  exit 1
fi

echo "find-java-home: ${checked} checks passed"
