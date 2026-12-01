package app.freshguard.shell

import java.io.ByteArrayInputStream
import java.io.File
import java.security.MessageDigest
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class UpdateVerifierTest {

    @get:Rule
    val folder = TemporaryFolder()

    private class FakeSigners(
        private val installed: String?,
        private val archive: String?,
    ) : SignerIdentity {
        override fun installed(): String? = installed
        override fun of(apk: File): String? = archive
    }

    private fun manifest(file: File, hash: String = sha256(file)): UpdateManifest = UpdateManifest(
        version = "1.2.3",
        versionCode = 10203,
        url = "https://example.com/freshguard-1.2.3.apk",
        sha256 = hash,
        size = file.length(),
        minSdk = 26,
        notesUrl = "https://example.com/notes",
        publishedAt = "2026-02-01T10:00:00Z",
    )

    private fun sha256(file: File): String = MessageDigest.getInstance("SHA-256")
        .digest(file.readBytes())
        .joinToString("") { byte -> "%02x".format(byte) }

    /** A real zip, so the archive check sees an archive rather than a stub. */
    private fun apk(name: String = "apk"): File {
        val file = folder.newFile(name)
        ZipOutputStream(file.outputStream()).use { zip ->
            zip.putNextEntry(ZipEntry("AndroidManifest.xml"))
            zip.write("not really a manifest".toByteArray())
            zip.closeEntry()
        }
        return file
    }

    @Test
    fun `the published APK signed by the installed key is verified`() {
        val file = apk()
        val verifier = UpdateVerifier(FakeSigners("11", "11"))

        assertEquals(Verification.Verified, verifier.verify(file, manifest(file)))
    }

    @Test
    fun `a hash that does not match the manifest is refused`() {
        val file = apk()
        val verifier = UpdateVerifier(FakeSigners("11", "11"))

        assertEquals(Verification.HashMismatch, verifier.verify(file, manifest(file, hash = "deadbeef")))
    }

    @Test
    fun `a truncated archive is refused even when its hash matches`() {
        val file = folder.newFile("truncated.apk")
        // Zip magic, then nothing: what a cancelled or cut download looks like.
        file.writeBytes(byteArrayOf('P'.code.toByte(), 'K'.code.toByte(), 3, 4))
        val verifier = UpdateVerifier(FakeSigners("11", "11"))

        assertEquals(Verification.NotAnArchive, verifier.verify(file, manifest(file)))
    }

    @Test
    fun `a file that is not an archive at all is refused before the signer is read`() {
        val file = folder.newFile("notes.apk")
        file.writeText("this is not an apk")
        val verifier = UpdateVerifier(FakeSigners("11", "11"))

        assertEquals(Verification.NotAnArchive, verifier.verify(file, manifest(file)))
    }

    @Test
    fun `an APK signed by another key is refused`() {
        val file = apk()
        val verifier = UpdateVerifier(FakeSigners("11", "22"))

        assertEquals(Verification.ForeignSigner, verifier.verify(file, manifest(file)))
    }

    @Test
    fun `an unreadable installed certificate is a refusal, never a pass`() {
        val file = apk()
        val verifier = UpdateVerifier(FakeSigners(null, "11"))

        assertEquals(Verification.ForeignSigner, verifier.verify(file, manifest(file)))
    }

    @Test
    fun `the hash comparison ignores case in the manifest`() {
        val file = apk()
        val verifier = UpdateVerifier(FakeSigners("11", "11"))

        assertEquals(Verification.Verified, verifier.verify(file, manifest(file, hash = sha256(file).uppercase())))
    }
}

class UpdateSourceTest {

    private class FakeTransport(private val bytes: ByteArray) : UpdateTransport {
        val requested = mutableListOf<String>()

        override fun open(url: String): java.io.InputStream {
            requested += url
            return ByteArrayInputStream(bytes)
        }
    }

    private fun manifest(size: Long) = UpdateManifest(
        version = "1.2.3",
        versionCode = 10203,
        url = "https://example.com/freshguard-1.2.3.apk",
        sha256 = "abc",
        size = size,
        minSdk = 26,
        notesUrl = "n",
        publishedAt = "p",
    )

    @Test
    fun `the manifest is fetched with a per-minute key and no cache`() {
        val transport = FakeTransport(
            """{"version":"1.2.3","versionCode":10203,"url":"u","sha256":"s","size":1,
                "minSdk":26,"notesUrl":"n","publishedAt":"p"}""".toByteArray(),
        )
        val source = UpdateSource("https://example.com/latest.json", transport)

        val parsed = source.manifest(minuteKey = 42)

        assertEquals("1.2.3", parsed?.version)
        assertEquals(listOf("https://example.com/latest.json?t=42"), transport.requested)
    }

    @Test
    fun `a kept per-minute key appends to an existing query`() {
        val transport = FakeTransport("{}".toByteArray())
        val source = UpdateSource("https://example.com/latest.json?v=1", transport)

        assertNull(source.manifest(minuteKey = 7))
        assertEquals(listOf("https://example.com/latest.json?v=1&t=7"), transport.requested)
    }

    @Test
    fun `a download shorter than the manifest says is not kept`() {
        val target = File(java.nio.file.Files.createTempDirectory("updates").toFile(), "a.apk")
        val source = UpdateSource("https://example.com/latest.json", FakeTransport(ByteArray(5)))

        val result = source.download(manifest(size = 10), target) { }

        assertNull(result)
        assertEquals("the partial file is removed", listOf<String>(), target.parentFile.list()!!.toList())
    }

    @Test
    fun `a download of the advertised size lands on the target`() {
        val directory = java.nio.file.Files.createTempDirectory("updates").toFile()
        val target = File(directory, "a.apk")
        val source = UpdateSource("https://example.com/latest.json", FakeTransport("hello".toByteArray()))

        val progress = mutableListOf<Int>()
        val result = source.download(manifest(size = 5), target) { progress += it }

        assertEquals(target, result)
        assertEquals("hello", result?.readText())
        assertEquals(listOf(100), progress)
    }
}
