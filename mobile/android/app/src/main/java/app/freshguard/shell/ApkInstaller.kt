package app.freshguard.shell

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Intent
import android.provider.Settings
import android.widget.Toast
import androidx.core.content.FileProvider
import androidx.core.net.toUri
import java.io.File

/**
 * The last step of the update, which Android insists on doing itself.
 *
 * The APK is handed over as a `FileProvider` content URI: a `file://` extra is
 * refused from API 24 onwards, and a granted read is scoped to this one intent.
 */
class ApkInstaller(private val activity: Activity) {

    /** Whether this app may install packages at all; false sends the user to settings. */
    fun canInstallPackages(): Boolean = activity.packageManager.canRequestPackageInstalls()

    /**
     * Sends the user to the per-app unknown-sources screen with the reason on
     * screen, so the grant prompt never appears out of nowhere mid-install.
     */
    fun requestInstallPackagesPermission() {
        Toast.makeText(activity, R.string.update_unknown_sources_body, Toast.LENGTH_LONG).show()
        val intent = Intent(
            Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
            "package:${activity.packageName}".toUri(),
        )
        activity.startActivity(intent)
    }

    fun install(apk: File) {
        val uri = FileProvider.getUriForFile(activity, authority(), apk)
        val install = Intent(Intent.ACTION_INSTALL_PACKAGE).apply {
            data = uri
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            putExtra(Intent.EXTRA_NOT_UNKNOWN_SOURCE, true)
            putExtra(Intent.EXTRA_RETURN_RESULT, true)
        }

        try {
            activity.startActivity(install)
        } catch (e: ActivityNotFoundException) {
            // A device without a package installer cannot be updated at all; the
            // banner keeps offering the release notes instead of dying silently.
            activity.startActivity(Intent(Intent.ACTION_VIEW, RELEASES_PAGE.toUri()))
        }
    }

    private fun authority(): String = "${activity.packageName}.files"

    private companion object {
        const val RELEASES_PAGE = "https://github.com/marcelorodrigo/freshguard/releases"
    }
}
