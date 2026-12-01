package app.freshguard.shell

import android.content.Context
import android.content.pm.PackageManager
import android.content.pm.Signature
import android.os.Build
import java.io.File
import java.security.MessageDigest

/**
 * The real signer comparison: the certificate this install was signed with
 * against the certificate inside the downloaded APK.
 *
 * A different key is what an attacker and a mistyped download look like, so the
 * comparison is exact and a missing certificate is a refusal, never a pass.
 */
class AndroidSignerIdentity(private val context: Context) : SignerIdentity {

    override fun installed(): String? = signatureOf(packageInfo(context.packageName, 0))

    override fun of(apk: File): String? {
        val archive = context.packageManager.getPackageArchiveInfo(apk.absolutePath, flags()) ?: return null
        return signatureOf(archive)
    }

    private fun packageInfo(packageName: String, extraFlags: Int) = runCatching {
        context.packageManager.getPackageInfo(packageName, flags() or extraFlags)
    }.getOrNull()

    private fun flags(): Int = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
        PackageManager.GET_SIGNING_CERTIFICATES
    } else {
        @Suppress("DEPRECATION")
        PackageManager.GET_SIGNATURES
    }

    private fun signatureOf(info: android.content.pm.PackageInfo?): String? {
        val signatures: Array<Signature> = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            val signing = info?.signingInfo ?: return null
            // A rotated key keeps the original certificate in the history; the
            // archive is signed with the current one, which is apkContentsSigners.
            signing.apkContentsSigners ?: signaturesOf(info)
        } else {
            signaturesOf(info)
        }

        val certificate = signatures.firstOrNull() ?: return null
        return MessageDigest.getInstance("SHA-256")
            .digest(certificate.toByteArray())
            .joinToString("") { byte -> "%02x".format(byte) }
    }

    @Suppress("DEPRECATION")
    private fun signaturesOf(info: android.content.pm.PackageInfo?): Array<Signature> =
        info?.signatures ?: emptyArray()
}
