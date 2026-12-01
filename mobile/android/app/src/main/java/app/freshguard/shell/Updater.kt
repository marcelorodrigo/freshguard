package app.freshguard.shell

import java.io.File

/** Where the updater stands, as the banner renders it. */
sealed interface UpdateState {

    /** Nothing checked yet, or the banner was dismissed. */
    data object Idle : UpdateState

    /** The manifest names a newer build than this install. */
    data class Available(val manifest: UpdateManifest) : UpdateState

    /** Bytes are arriving; [percent] is 0 to 100. */
    data class Downloading(val manifest: UpdateManifest, val percent: Int) : UpdateState

    /** Downloaded and verified; one tap plus the system dialog installs it. */
    data class Ready(val manifest: UpdateManifest, val apk: File) : UpdateState

    /** The manifest is newer, but this phone is too old for it. */
    data class NeedsNewerAndroid(val manifest: UpdateManifest) : UpdateState

    /** Handed to the system installer; the app is about to be replaced. */
    data object Installing : UpdateState

    /** The download or the verification refused the file. */
    data class Failed(val manifest: UpdateManifest?) : UpdateState

    /** Checked, and this is the newest version. */
    data object UpToDate : UpdateState
}

/**
 * Checks the published manifest, downloads, verifies and hands the APK to the
 * installer.
 *
 * Unattended installation is not available to a normal app, so nothing here
 * pretends otherwise: the detection, the download and the verification are
 * silent, the install is one tap and a system dialog.
 */
class Updater(
    private val source: UpdateSource,
    private val verifier: UpdateVerifier,
    private val installs: ApkInstaller,
    private val installedVersionCode: () -> Int,
    private val installedSdk: () -> Int,
    private val downloads: File,
    private val minuteKey: () -> Long,
    private val report: (UpdateState) -> Unit,
) {

    /** Runs the check on the caller's thread; [report] is what leaves it. */
    fun check() {
        val manifest = source.manifest(minuteKey())
        if (manifest == null) {
            report(UpdateState.Failed(null))
            return
        }
        if (!manifest.isNewerThan(installedVersionCode())) {
            report(UpdateState.UpToDate)
            return
        }
        if (manifest.minSdk > installedSdk()) {
            report(UpdateState.NeedsNewerAndroid(manifest))
            return
        }

        report(UpdateState.Available(manifest))
    }

    /**
     * Downloads what [check] offered and verifies it. A refusal deletes the file
     * so a failed verification cannot be retried into an install.
     */
    fun download(manifest: UpdateManifest) {
        val target = File(downloads, "freshguard-${manifest.versionCode}.apk")
        report(UpdateState.Downloading(manifest, 0))

        val downloaded = source.download(manifest, target) { percent ->
            report(UpdateState.Downloading(manifest, percent))
        }
        if (downloaded == null) {
            report(UpdateState.Failed(manifest))
            return
        }

        if (verifier.verify(downloaded, manifest) != Verification.Verified) {
            downloaded.delete()
            report(UpdateState.Failed(manifest))
            return
        }

        report(UpdateState.Ready(manifest, downloaded))
    }

    /**
     * Hands the verified APK to Android. Unknown sources is checked first, so the
     * grant prompt never appears mid-install and reads as a failure.
     */
    fun install(manifest: UpdateManifest, apk: File) {
        if (!installs.canInstallPackages()) {
            installs.requestInstallPackagesPermission()
            report(UpdateState.Ready(manifest, apk))
            return
        }
        report(UpdateState.Installing)
        installs.install(apk)
    }

    /** Removes a downloaded APK once it is no longer offered. */
    fun discard(apk: File) {
        apk.delete()
    }
}
