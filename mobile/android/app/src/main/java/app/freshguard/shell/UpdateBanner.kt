package app.freshguard.shell

import android.app.Activity
import android.widget.TextView
import androidx.core.view.isVisible
import app.freshguard.shell.databinding.ViewUpdateBannerBinding
import java.io.File

/** What the banner asks the activity to do; the activity owns the threads. */
interface UpdateActions {
    fun download(manifest: UpdateManifest)
    fun install(manifest: UpdateManifest, apk: File)
    fun openNotes(url: String)
    fun dismiss(ready: UpdateState.Ready?)
}

/**
 * Renders one [UpdateState] onto the banner, and onto the setup screen's single
 * status line.
 *
 * A banner, never a modal: an update must not stand between the household and
 * the list. It lives above the WebView on the app screen and at the bottom of
 * the setup screen, and both use this one renderer.
 */
class UpdateBanner(private val activity: Activity, private val actions: UpdateActions) {

    fun render(
        banner: ViewUpdateBannerBinding?,
        status: TextView?,
        state: UpdateState,
    ) {
        if (banner == null) return

        status?.isVisible = state is UpdateState.UpToDate
        if (state is UpdateState.UpToDate) {
            status?.setText(R.string.update_no_update)
            banner.root.isVisible = false
            return
        }
        if (state is UpdateState.Idle) {
            banner.root.isVisible = false
            return
        }

        banner.root.isVisible = true
        banner.updateProgress.isVisible = state is UpdateState.Downloading
        banner.updateAction.isVisible = state.hasAction()
        banner.updateNotes.isVisible = state.manifest() != null
        banner.updateDismiss.isVisible = state.isDismissable()

        applyAction(banner, state)
        applyText(banner, state)
        applyButtons(banner, state)
    }

    private fun applyText(banner: ViewUpdateBannerBinding, state: UpdateState) {
        val version = state.manifest()?.version.orEmpty()

        when (state) {
            is UpdateState.Available -> {
                banner.updateTitle.setText(R.string.update_available_title)
                banner.updateBody.text = activity.getString(R.string.update_available_body, version)
            }

            is UpdateState.Downloading -> {
                banner.updateTitle.setText(R.string.update_available_title)
                banner.updateBody.text = activity.getString(R.string.update_downloading, state.percent)
                banner.updateProgress.progress = state.percent
            }

            is UpdateState.Ready -> {
                banner.updateTitle.setText(R.string.update_ready_title)
                banner.updateBody.text = activity.getString(R.string.update_ready_body, version)
            }

            is UpdateState.Installing -> {
                banner.updateTitle.setText(R.string.update_ready_title)
                banner.updateBody.setText(R.string.update_installing)
            }

            is UpdateState.NeedsNewerAndroid -> {
                banner.updateTitle.setText(R.string.update_available_title)
                banner.updateBody.setText(R.string.update_needs_newer_android)
            }

            is UpdateState.Failed -> {
                banner.updateTitle.setText(R.string.update_failed)
                banner.updateBody.text = state.manifest()
                    ?.let { activity.getString(R.string.update_available_body, it.version) }
                    .orEmpty()
            }

            UpdateState.Idle, UpdateState.UpToDate -> Unit
        }
    }

    private fun applyAction(banner: ViewUpdateBannerBinding, state: UpdateState) {
        when (state) {
            is UpdateState.Available -> {
                banner.updateAction.setText(R.string.update_download)
                banner.updateAction.setOnClickListener { actions.download(state.manifest) }
            }

            is UpdateState.Ready -> {
                banner.updateAction.setText(R.string.update_install)
                banner.updateAction.setOnClickListener { actions.install(state.manifest, state.apk) }
            }

            is UpdateState.Failed -> {
                banner.updateAction.setText(R.string.update_retry)
                banner.updateAction.setOnClickListener {
                    state.manifest()?.let(actions::download)
                }
            }

            else -> banner.updateAction.setOnClickListener(null)
        }
    }

    private fun applyButtons(banner: ViewUpdateBannerBinding, state: UpdateState) {
        val notes = state.manifest()?.notesUrl
        banner.updateNotes.setOnClickListener { if (notes != null) actions.openNotes(notes) }

        banner.updateDismiss.setOnClickListener {
            actions.dismiss(state as? UpdateState.Ready)
        }
    }

    private fun UpdateState.manifest(): UpdateManifest? = when (this) {
        is UpdateState.Available -> manifest
        is UpdateState.Downloading -> manifest
        is UpdateState.Ready -> manifest
        is UpdateState.NeedsNewerAndroid -> manifest
        is UpdateState.Failed -> manifest
        else -> null
    }

    private fun UpdateState.hasAction(): Boolean = when (this) {
        is UpdateState.Available, is UpdateState.Ready -> true
        // "Try again" needs something to retry.
        is UpdateState.Failed -> manifest != null
        else -> false
    }

    private fun UpdateState.isDismissable(): Boolean = when (this) {
        is UpdateState.Available, is UpdateState.Ready, is UpdateState.NeedsNewerAndroid -> true
        else -> false
    }
}
