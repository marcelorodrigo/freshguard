package app.freshguard.shell

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The manifest has to declare what the code asks the platform for.
 *
 * A missing `<uses-permission>` does not fail a build, a lint run or a test: the
 * call simply answers `false` or throws at runtime. `canRequestPackageInstalls()`
 * without `REQUEST_INSTALL_PACKAGES` returns false forever and the app never
 * appears in the unknown-sources list, which left the whole updater unreachable
 * while every gate was green. That is mechanical, so it is checked here.
 */
class AndroidManifestTest {

    /** Works whether Gradle runs the test from the module or the repository root. */
    private val module: File = generateSequence(File("").absoluteFile) { it.parentFile }
        .firstOrNull { File(it, MANIFEST).isFile }
        ?: error("no $MANIFEST above ${File("").absolutePath}")

    private val manifest: String = File(module, MANIFEST).readText()

    private val sources: String = File(module, "src/main/java")
        .walkTopDown()
        .filter { it.isFile && it.extension == "kt" }
        .joinToString("\n") { it.readText() }

    private val declared: Set<String> =
        Regex("""android:name="android\.permission\.([A-Z_]+)"""")
            .findAll(manifest)
            .map { it.groupValues[1] }
            .toSet()

    /**
     * Calls whose permission the platform implies rather than names, so the
     * source scan below cannot see it. One entry per API the shell uses.
     */
    private val implied: Map<String, String> = mapOf(
        "canRequestPackageInstalls(" to "REQUEST_INSTALL_PACKAGES",
        "registerDefaultNetworkCallback(" to "ACCESS_NETWORK_STATE",
    )

    @Test
    fun `every permission the code names is declared`() {
        val named = Regex("""Manifest\.permission\.([A-Z_]+)""")
            .findAll(sources)
            .map { it.groupValues[1] }
            .toSet()

        assertTrue("the scan found no permissions at all", named.isNotEmpty())
        assertEquals("undeclared permissions in AndroidManifest.xml", emptySet<String>(), named - declared)
    }

    @Test
    fun `every platform call that implies a permission has it declared`() {
        for ((call, permission) in implied) {
            if (!sources.contains(call)) continue

            assertTrue(
                "$call needs android.permission.$permission in AndroidManifest.xml",
                permission in declared,
            )
        }
    }

    @Test
    fun `no permission is declared twice`() {
        val all = Regex("""android:name="android\.permission\.([A-Z_]+)"""")
            .findAll(manifest)
            .map { it.groupValues[1] }
            .toList()

        assertEquals(all.size, all.toSet().size)
    }

    private companion object {
        const val MANIFEST = "src/main/AndroidManifest.xml"
    }
}
