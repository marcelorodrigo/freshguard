package app.freshguard.shell

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class UpdateManifestTest {

    private fun manifest(overrides: String = ""): String {
        val fields = mutableListOf(
            "\"version\":\"1.2.3\"",
            "\"versionCode\":10203",
            "\"url\":\"https://example.com/freshguard-1.2.3.apk\"",
            "\"sha256\":\"abc123\"",
            "\"size\":1234",
            "\"minSdk\":26",
            "\"notesUrl\":\"https://example.com/notes\"",
            "\"publishedAt\":\"2026-02-01T10:00:00Z\"",
        )
        if (overrides.isNotEmpty()) fields += overrides
        return fields.joinToString(",", "{", "}")
    }

    @Test
    fun `a published manifest parses`() {
        val parsed = UpdateManifest.parse(manifest())

        assertEquals("1.2.3", parsed?.version)
        assertEquals(10203, parsed?.versionCode)
        assertEquals("https://example.com/freshguard-1.2.3.apk", parsed?.url)
        assertEquals("abc123", parsed?.sha256)
        assertEquals(1234L, parsed?.size)
        assertEquals(26, parsed?.minSdk)
        assertEquals("https://example.com/notes", parsed?.notesUrl)
        assertEquals("2026-02-01T10:00:00Z", parsed?.publishedAt)
    }

    @Test
    fun `unknown fields are ignored`() {
        assertTrue(UpdateManifest.parse(manifest("\"future\":true")) != null)
    }

    @Test
    fun `a manifest missing a field is refused`() {
        val missingVersion = """{"versionCode":10203,"url":"u","sha256":"s","size":1,
            "minSdk":26,"notesUrl":"n","publishedAt":"p"}"""

        assertNull(UpdateManifest.parse(missingVersion))
        assertNull(UpdateManifest.parse("{}"))
        assertNull(UpdateManifest.parse("not json"))
        assertNull(UpdateManifest.parse(""))
    }

    @Test
    fun `a manifest with a field of the wrong type is refused`() {
        assertNull("the version code is a string", UpdateManifest.parse(manifest("\"versionCode\":\"10203\"")))
        assertNull("the size is a string", UpdateManifest.parse("""{
            "version":"1","versionCode":10203,"url":"u","sha256":"s","size":"1234",
            "minSdk":26,"notesUrl":"n","publishedAt":"p"}"""))
        assertNull("the version is a number", UpdateManifest.parse("""{
            "version":1,"versionCode":10203,"url":"u","sha256":"s","size":1,
            "minSdk":26,"notesUrl":"n","publishedAt":"p"}"""))
    }

    @Test
    fun `a manifest with no usable identity is refused`() {
        assertNull("blank hash", UpdateManifest.parse(manifest().replace("abc123", "")))
        assertNull("zero version code", UpdateManifest.parse(manifest("\"versionCode\":0")))
    }

    @Test
    fun `an update is offered only above the installed version code`() {
        val parsed = UpdateManifest.parse(manifest())!!

        assertTrue(parsed.isNewerThan(10202))
        assertFalse("the same build is not an update", parsed.isNewerThan(10203))
        assertFalse("a downgrade is not an update", parsed.isNewerThan(10204))
    }
}
