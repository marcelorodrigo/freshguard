package app.freshguard.shell

import java.io.File
import java.security.MessageDigest
import java.util.zip.ZipFile

/** What comparing the downloaded APK with the manifest and this install found. */
sealed interface Verification {

    /** The bytes are the published APK and the signer is the one already installed. */
    data object Verified : Verification

    /** The file is not the one the manifest describes: discard it. */
    data object HashMismatch : Verification

    /** The download is truncated or is not an APK at all. */
    data object NotAnArchive : Verification

    /** A different signing key: installing this would replace the app with a stranger's. */
    data object ForeignSigner : Verification
}

/**
 * The signing identity of an APK and of this install, injected so the comparison
 * can be tested on the JVM where `PackageManager` does not exist.
 */
interface SignerIdentity {
    /** The installed app's signing certificate, sha256 hex, or null when it cannot be read. */
    fun installed(): String?

    /** The signing certificate inside an APK file, sha256 hex, or null. */
    fun of(apk: File): String?
}

/**
 * Proves a downloaded file is the published APK, in the only order that makes
 * sense: cheap bytes first, then structure, then identity.
 *
 * A lost or rotated key means no installed copy could ever update, so a foreign
 * signer is a hard stop and never a warning the user may dismiss.
 */
class UpdateVerifier(private val signers: SignerIdentity) {

    fun verify(apk: File, manifest: UpdateManifest): Verification {
        if (!apk.isFile) return Verification.NotAnArchive
        if (sha256(apk) != manifest.sha256.trim().lowercase()) return Verification.HashMismatch
        if (!opensAsArchive(apk)) return Verification.NotAnArchive

        val expected = signers.installed() ?: return Verification.ForeignSigner
        val actual = signers.of(apk) ?: return Verification.NotAnArchive
        if (!expected.equals(actual, ignoreCase = true)) return Verification.ForeignSigner

        return Verification.Verified
    }

    private fun sha256(file: File): String {
        val digest = MessageDigest.getInstance("SHA-256")
        file.inputStream().use { stream ->
            val buffer = ByteArray(DEFAULT_BUFFER_SIZE)
            while (true) {
                val read = stream.read(buffer)
                if (read < 0) break
                digest.update(buffer, 0, read)
            }
        }
        return digest.digest().joinToString("") { byte -> "%02x".format(byte) }
    }

    /** An APK is a zip; opening it is what catches a truncated download. */
    private fun opensAsArchive(file: File): Boolean {
        val magic = ByteArray(2)
        file.inputStream().use { stream ->
            if (stream.read(magic) != magic.size) return false
        }
        if (magic[0] != 'P'.code.toByte() || magic[1] != 'K'.code.toByte()) return false

        return runCatching {
            ZipFile(file).use { archive -> archive.size() > 0 }
        }.getOrDefault(false)
    }
}
