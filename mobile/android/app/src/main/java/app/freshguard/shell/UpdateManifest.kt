package app.freshguard.shell

import org.json.JSONObject

/**
 * One published APK, as the rolling pointer release on
 * `android-latest/latest.json` describes it.
 *
 * The manifest is the only thing the app fetches to decide whether to update,
 * and its `url` is tag-pinned, so a stale copy is old but never points at the
 * wrong bytes.
 */
data class UpdateManifest(
    val version: String,
    val versionCode: Int,
    val url: String,
    val sha256: String,
    val size: Long,
    val minSdk: Int,
    val notesUrl: String,
    val publishedAt: String,
) {

    /** True only when the pointer release names something newer than this install. */
    fun isNewerThan(installedVersionCode: Int): Boolean = versionCode > installedVersionCode

    companion object {

        /**
         * Strict on purpose: a manifest missing a field, or carrying a number as
         * a string, is refused rather than repaired. The updater then reports
         * "no update" instead of downloading something it cannot verify.
         */
        fun parse(body: String): UpdateManifest? {
            val raw = runCatching { JSONObject(body) }.getOrNull() ?: return null

            val version = raw.opt("version") as? String ?: return null
            val url = raw.opt("url") as? String ?: return null
            val sha256 = raw.opt("sha256") as? String ?: return null
            val notesUrl = raw.opt("notesUrl") as? String ?: return null
            val publishedAt = raw.opt("publishedAt") as? String ?: return null
            val versionCode = raw.opt("versionCode") as? Int ?: return null
            val minSdk = raw.opt("minSdk") as? Int ?: return null
            val size = raw.opt("size") as? Long ?: (raw.opt("size") as? Int)?.toLong() ?: return null

            if (version.isBlank() || url.isBlank() || sha256.isBlank()) return null
            if (versionCode <= 0 || minSdk <= 0) return null

            return UpdateManifest(
                version = version,
                versionCode = versionCode,
                url = url,
                sha256 = sha256,
                size = size,
                minSdk = minSdk,
                notesUrl = notesUrl,
                publishedAt = publishedAt,
            )
        }
    }
}
