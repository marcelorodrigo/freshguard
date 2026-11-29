package app.freshguard.shell

import android.Manifest
import android.annotation.SuppressLint
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Bundle
import android.os.IBinder
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.webkit.CookieManager
import android.webkit.PermissionRequest
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.isVisible
import app.freshguard.shell.databinding.ActivityMainBinding
import app.freshguard.shell.databinding.ViewSetupBinding
import app.freshguard.shell.databinding.ViewWebBinding

/**
 * The whole app: ask for a server address once, then stay out of the way while
 * the SPA runs inside a [WebView].
 *
 * There is no JavaScript bridge, no notification channel and no bundled web
 * assets (decision D12) — v2 adds the bridge, not this file.
 */
class MainActivity : AppCompatActivity() {

    private lateinit var content: ActivityMainBinding
    private lateinit var store: ServerAddressStore

    private var setup: ViewSetupBinding? = null
    private var web: ViewWebBinding? = null

    /** Where the address screen goes back to, when it was opened from the web view. */
    private var setupReturnUrl: String? = null

    /** A page asking for the camera while we wait for the runtime permission. */
    private var pendingWebPermission: PermissionRequest? = null

    private val cameraPermission = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        val request = pendingWebPermission
        pendingWebPermission = null
        when {
            request == null -> Unit
            granted -> request.grant(arrayOf(PermissionRequest.RESOURCE_VIDEO_CAPTURE))
            else -> {
                request.deny()
                Toast.makeText(this, R.string.camera_denied, Toast.LENGTH_LONG).show()
            }
        }
    }

    private val backCallback = object : OnBackPressedCallback(true) {
        override fun handleOnBackPressed() {
            val returnUrl = setupReturnUrl
            when {
                // Web history first, so an in-app link does not close the app.
                // Going back from under the error panel would leave a working
                // page hidden, so reveal the WebView again on the way.
                web?.webView?.canGoBack() == true -> web?.let { binding ->
                    binding.errorPanel.isVisible = false
                    binding.webView.isVisible = true
                    binding.webView.goBack()
                }
                // Changing the address is a detour, not a new destination.
                setup != null && returnUrl != null -> {
                    setupReturnUrl = null
                    showWeb(returnUrl)
                }
                else -> finish()
            }
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        content = ActivityMainBinding.inflate(layoutInflater)
        setContentView(content.root)

        // Edge-to-edge is enforced from API 35: without this the setup screen's
        // title sits under the status bar, and an open keyboard covers the
        // Connect button instead of scrolling to it.
        ViewCompat.setOnApplyWindowInsetsListener(content.content) { view, windowInsets ->
            val bars = windowInsets.getInsets(
                WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout(),
            )
            val ime = windowInsets.getInsets(WindowInsetsCompat.Type.ime())
            view.setPadding(bars.left, bars.top, bars.right, maxOf(bars.bottom, ime.bottom))
            windowInsets
        }

        store = ServerAddressStore(this)
        CookieManager.getInstance().setAcceptCookie(true)
        onBackPressedDispatcher.addCallback(this, backCallback)

        open(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        // singleTop: the launcher shortcut reuses this instance.
        setIntent(intent)
        open(intent)
    }

    /**
     * The launcher shortcut asks for the address screen; anything else means
     * "carry on where the stored address points".
     */
    private fun open(intent: Intent?) {
        val saved = store.load()
        when {
            intent?.action == ACTION_CHANGE_SERVER -> showSetup(prefill = saved, returnTo = saved)
            saved == null -> showSetup()
            else -> showWeb(saved)
        }
    }

    // region setup

    private fun showSetup(prefill: String? = null, returnTo: String? = null) {
        teardownWeb()
        content.content.removeAllViews()
        setupReturnUrl = returnTo
        val binding = ViewSetupBinding.inflate(layoutInflater, content.content, true)
        setup = binding

        binding.address.setText(prefill ?: store.load().orEmpty())
        binding.address.setSelection(binding.address.text.length)
        binding.error.isVisible = false

        binding.connect.setOnClickListener { connect(binding) }
        binding.address.setOnEditorActionListener { _, actionId, _ ->
            if (actionId != EditorInfo.IME_ACTION_GO) {
                false
            } else {
                connect(binding)
                true
            }
        }
    }

    private fun connect(binding: ViewSetupBinding) {
        when (val parsed = ServerAddress.parse(binding.address.text.toString())) {
            is ServerAddress.Invalid -> {
                binding.error.setText(messageFor(parsed.reason))
                binding.error.isVisible = true
            }

            is ServerAddress.Valid -> {
                hideKeyboard(binding.address.windowToken)
                store.save(parsed.url)
                setupReturnUrl = null
                showWeb(parsed.url)
            }
        }
    }

    private fun messageFor(reason: ServerAddress.Reason): Int = when (reason) {
        ServerAddress.Reason.EMPTY -> R.string.setup_error_empty
        ServerAddress.Reason.MALFORMED -> R.string.setup_error_malformed
        ServerAddress.Reason.UNSUPPORTED_SCHEME -> R.string.setup_error_unsupported_scheme
    }

    private fun hideKeyboard(token: IBinder) {
        getSystemService(InputMethodManager::class.java)
            ?.hideSoftInputFromWindow(token, 0)
    }

    // endregion

    // region web

    @SuppressLint("SetJavaScriptEnabled")
    private fun showWeb(url: String) {
        teardownWeb()
        content.content.removeAllViews()
        setup = null

        val binding = ViewWebBinding.inflate(layoutInflater, content.content, true)
        web = binding

        with(binding.webView.settings) {
            javaScriptEnabled = true
            // The SPA keeps the locale preference in localStorage.
            domStorageEnabled = true
            mediaPlaybackRequiresUserGesture = true
        }

        binding.webView.webViewClient = object : WebViewClient() {
            override fun onReceivedError(
                view: WebView,
                request: WebResourceRequest,
                error: WebResourceError,
            ) {
                // A subresource failing (an avatar, a font) is not a reason to
                // hide a working app; only the document itself matters.
                if (request.isForMainFrame) showLoadError(binding)
            }
        }

        // Barcode scanning is the only thing the page asks the device for. A
        // WebView denies every request without a WebChromeClient, so this is
        // what makes the camera work at all once the app holds the permission.
        binding.webView.webChromeClient = object : WebChromeClient() {
            override fun onPermissionRequest(request: PermissionRequest) {
                if (!request.resources.contains(PermissionRequest.RESOURCE_VIDEO_CAPTURE)) {
                    request.deny()
                    return
                }
                if (holdsCameraPermission()) {
                    request.grant(arrayOf(PermissionRequest.RESOURCE_VIDEO_CAPTURE))
                    return
                }
                pendingWebPermission?.deny()
                pendingWebPermission = request
                cameraPermission.launch(Manifest.permission.CAMERA)
            }

            override fun onPermissionRequestCanceled(request: PermissionRequest) {
                if (pendingWebPermission === request) pendingWebPermission = null
            }
        }

        binding.retry.setOnClickListener {
            binding.errorPanel.isVisible = false
            binding.webView.isVisible = true
            binding.webView.loadUrl(url)
        }

        binding.changeAddress.setOnClickListener {
            showSetup(prefill = url)
        }

        binding.webView.loadUrl(url)
    }

    private fun showLoadError(binding: ViewWebBinding) {
        binding.errorPanel.isVisible = true
        binding.webView.isVisible = false
    }

    private fun holdsCameraPermission(): Boolean =
        ContextCompat.checkSelfPermission(this, Manifest.permission.CAMERA) ==
            PackageManager.PERMISSION_GRANTED

    private fun teardownWeb() {
        web?.webView?.let { view ->
            view.loadUrl("about:blank")
            // Detach before destroying: a WebView still in the hierarchy is a
            // leak, and onDestroy() runs without the caller clearing views.
            (view.parent as? ViewGroup)?.removeView(view)
            view.destroy()
        }
        web = null
    }

    // endregion

    override fun onPause() {
        super.onPause()
        // WebView keeps cookies in a SQLite file it flushes lazily. Without this
        // the session can be lost when Android kills the process in the
        // background, which reads as "the app logged me out again".
        CookieManager.getInstance().flush()
        web?.webView?.onPause()
    }

    override fun onResume() {
        super.onResume()
        web?.webView?.onResume()
    }

    override fun onDestroy() {
        teardownWeb()
        super.onDestroy()
    }

    companion object {
        /** Started by the launcher shortcut; see `res/xml/shortcuts.xml`. */
        private const val ACTION_CHANGE_SERVER = "app.freshguard.shell.CHANGE_SERVER"
    }
}
