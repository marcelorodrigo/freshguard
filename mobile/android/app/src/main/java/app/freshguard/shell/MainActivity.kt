package app.freshguard.shell

import android.Manifest
import android.annotation.SuppressLint
import android.content.Intent
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Color
import android.graphics.drawable.ColorDrawable
import android.net.ConnectivityManager
import android.net.Network
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.IBinder
import android.provider.Settings
import android.util.TypedValue
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.webkit.CookieManager
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebStorage
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AlertDialog
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.net.toUri
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.isVisible
import app.freshguard.shell.databinding.ActivityMainBinding
import app.freshguard.shell.databinding.ViewSetupBinding
import app.freshguard.shell.databinding.ViewUpdateBannerBinding
import app.freshguard.shell.databinding.ViewWebBinding
import java.io.File
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors

/**
 * The whole app: prove a server address, then host that server's own SPA and
 * hand it the capabilities a browser does not have.
 *
 * Kotlin grows only where a browser cannot go — the bridge, notifications, the
 * updater and the release plumbing. Every screen the household uses is the
 * server's own (decision D12 in `docs/REWRITE.md`).
 */
class MainActivity : AppCompatActivity() {

    private lateinit var content: ActivityMainBinding
    private lateinit var store: ServerAddressStore
    private lateinit var probe: ServerProbe
    private lateinit var reminders: ReminderCenter
    private lateinit var upgrades: Updater

    private val bridgeInstaller = ShellWebViewInstaller()
    private val io: ExecutorService = Executors.newSingleThreadExecutor()

    private var setup: ViewSetupBinding? = null
    private var web: ViewWebBinding? = null

    /** Where the address screen goes back to, when it was opened from the web view. */
    private var setupReturnUrl: String? = null

    /** A page asking for the camera while we wait for the runtime permission. */
    private var pendingWebPermission: PermissionRequest? = null

    /** What to do once the local-network grant is answered. */
    private var pendingLocalNetworkAction: (() -> Unit)? = null

    /** The bridge call waiting on the notification permission. */
    private var pendingNotifications: ((Boolean) -> Unit)? = null

    /** A deep link the SPA route has to receive once the page loads. */
    private var pendingPath: String? = null

    /** Set while a WebView is open on a login wall, so the load is proved again. */
    private var verifyAfterSignIn = false

    /** The address the last probe was for: "Sign in here" belongs to it. */
    private var loginWallUrl: String? = null

    /** Bumped per probe, so a slower earlier attempt cannot answer for a newer one. */
    private var probeAttempt = 0

    /** Set while a default-network callback is registered, so it is registered once. */
    private var retryArmed = false

    private var updateState: UpdateState = UpdateState.Idle
    private var networkCallback: ConnectivityManager.NetworkCallback? = null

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

    private val localNetworkPermission = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        val action = pendingLocalNetworkAction
        pendingLocalNetworkAction = null
        when {
            action == null -> Unit
            granted -> action()
            else -> setup?.let { showLocalNetworkDenied(it) }
        }
    }

    private val notificationPermission = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        val waiting = pendingNotifications
        pendingNotifications = null
        waiting?.invoke(granted)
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
        probe = ServerProbe(HttpProbeTransport())
        reminders = ReminderCenter.forContext(this)
        upgrades = Updater(
            source = UpdateSource(MANIFEST_URL),
            verifier = UpdateVerifier(AndroidSignerIdentity(this)),
            installs = ApkInstaller(this),
            installedVersionCode = { installedVersionCode() },
            installedSdk = { Build.VERSION.SDK_INT },
            downloads = File(cacheDir, "updates"),
            minuteKey = { System.currentTimeMillis() / 60_000 },
            report = { state -> runOnUiThread { showUpdate(state) } },
        )

        CookieManager.getInstance().setAcceptCookie(true)
        onBackPressedDispatcher.addCallback(this, backCallback)

        open(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        // singleTop: the launcher shortcut and the notification tap reuse this instance.
        setIntent(intent)
        open(intent)
    }

    /**
     * The launcher shortcut asks for the address screen, a notification tap asks
     * for a route, and anything else means "carry on where the stored address
     * points".
     */
    private fun open(intent: Intent?) {
        pendingPath = intent?.getStringExtra(EXTRA_PATH)
        val saved = store.load()
        when {
            intent?.action == ACTION_CHANGE_SERVER -> showSetup(prefill = saved, returnTo = saved)
            saved == null -> showSetup()
            else -> startStored(saved)
        }
    }

    /**
     * A stored address is proved again on every launch, from the setup screen:
     * the probe is one request, and a server that moved, a certificate that
     * expired or a stranger on the same address must not load a page the user
     * cannot interpret. The local-network grant comes first because the probe is
     * itself LAN traffic.
     */
    private fun startStored(url: String) {
        val binding = showSetup(prefill = url)
        ensureLocalNetwork(url) { probeAddress(binding, url) }
    }

    // region setup

    private fun showSetup(prefill: String? = null, returnTo: String? = null): ViewSetupBinding {
        teardownWeb()
        content.content.removeAllViews()
        setupReturnUrl = returnTo
        val binding = ViewSetupBinding.inflate(layoutInflater, content.content, true)
        setup = binding

        binding.address.setText(prefill ?: store.load().orEmpty())
        binding.address.setSelection(binding.address.text.length)
        binding.error.isVisible = false
        binding.progress.isVisible = false
        binding.retry.isVisible = false
        binding.signIn.isVisible = false
        binding.openSettings.isVisible = false
        binding.updateStatus.isVisible = false

        binding.connect.setOnClickListener { connect(binding) }
        binding.retry.setOnClickListener { connect(binding) }
        binding.signIn.setOnClickListener { signIn(binding) }
        binding.openSettings.setOnClickListener { openAppSettings() }
        binding.checkUpdates.setOnClickListener { checkForUpdates() }
        binding.address.setOnEditorActionListener { _, actionId, _ ->
            if (actionId != EditorInfo.IME_ACTION_GO) {
                false
            } else {
                connect(binding)
                true
            }
        }

        renderUpdate()
        return binding
    }

    private fun connect(binding: ViewSetupBinding) {
        when (val parsed = ServerAddress.parse(binding.address.text.toString())) {
            is ServerAddress.Invalid -> showSetupMessage(binding, messageFor(parsed.reason))
            is ServerAddress.Valid -> {
                hideKeyboard(binding.address.windowToken)
                ensureLocalNetwork(parsed.url) {
                    if (parsed.url.startsWith("http://")) {
                        confirmCleartext(binding, parsed.url)
                    } else {
                        probeAddress(binding, parsed.url)
                    }
                }
            }
        }
    }

    /**
     * A local server is usually plain http, which the shell accepts but never
     * hides: the user says out loud that this is the trade.
     */
    private fun confirmCleartext(binding: ViewSetupBinding, url: String) {
        AlertDialog.Builder(this)
            .setTitle(R.string.setup_cleartext_title)
            .setMessage(R.string.setup_cleartext_body)
            .setPositiveButton(R.string.setup_cleartext_continue) { _, _ -> probeAddress(binding, url) }
            .setNegativeButton(R.string.setup_cleartext_cancel, null)
            .show()
    }

    /**
     * Asking the server what it is, before the WebView loads anything. A wrong
     * address, a stranger's server, an untrusted certificate and a login wall
     * each get their own answer instead of one blank page.
     */
    private fun probeAddress(binding: ViewSetupBinding, url: String) {
        binding.error.isVisible = false
        binding.retry.isVisible = false
        binding.signIn.isVisible = false
        binding.openSettings.isVisible = false
        binding.progress.isVisible = true
        loginWallUrl = null

        val attempt = ++probeAttempt
        io.execute {
            val result = probe.probe(url)
            runOnUiThread {
                // A newer address is already in flight: this answer is about an
                // address the user has moved on from, so it must not save or open.
                if (attempt != probeAttempt) return@runOnUiThread
                if (setup !== binding) return@runOnUiThread
                binding.connect.isEnabled = true
                binding.progress.isVisible = false
                applyProbeResult(binding, url, result)
            }
        }
    }

    private fun applyProbeResult(binding: ViewSetupBinding, url: String, result: ProbeResult) {
        when (result) {
            is ProbeResult.Ok -> {
                disarmNetworkRetry()
                startSession(binding, url)
            }

            ProbeResult.NoNetwork -> {
                showSetupMessage(binding, R.string.probe_no_network)
                binding.retry.isVisible = true
                armNetworkRetry(binding, url)
            }

            ProbeResult.Untrusted -> {
                showSetupMessage(binding, R.string.probe_untrusted)
                binding.retry.isVisible = true
            }

            ProbeResult.NotFreshGuard -> showSetupMessage(binding, R.string.probe_not_freshguard)

            ProbeResult.LoginWall -> {
                showSetupMessage(binding, R.string.probe_login_wall)
                loginWallUrl = url
                binding.signIn.isVisible = true
            }
        }
    }

    private fun startSession(binding: ViewSetupBinding, url: String) {
        disarmNetworkRetry()
        store.save(url)
        setupReturnUrl = null
        showWeb(url)
    }

    /**
     * A wall the user already passed answers with a cookie, so the probe is worth
     * repeating.
     *
     * This only applies to the address that produced the wall. If the field has
     * been edited since, the new address goes through the whole flow — grant,
     * cleartext confirmation, probe — rather than skipping it.
     */
    private fun signIn(binding: ViewSetupBinding) {
        val parsed = ServerAddress.parse(binding.address.text.toString())
        val checked = loginWallUrl
        if (parsed !is ServerAddress.Valid || checked == null || parsed.url != checked) {
            loginWallUrl = null
            connect(binding)
            return
        }

        store.save(checked)
        setupReturnUrl = null
        verifyAfterSignIn = true
        showWeb(checked)
    }

    private fun showSetupMessage(binding: ViewSetupBinding, message: Int) {
        binding.error.setText(message)
        binding.error.isVisible = true
    }

    /**
     * Every path that is about to talk to a LAN address comes through here, so
     * the grant exists before the first packet: the probe, the WebView, and a
     * stored address on a fresh launch.
     *
     * Whether the destination is local is decided by its resolved address, off
     * the main thread, because that is what the permission follows. A public
     * hostname that resolves into the LAN needs the grant just as much as
     * `192.168.1.10` does.
     */
    @SuppressLint("InlinedApi")
    private fun ensureLocalNetwork(url: String, then: () -> Unit) {
        if (!localNetworkGrantMissing()) {
            then()
            return
        }

        io.execute {
            val local = ServerAddress.isLocal(url)
            runOnUiThread {
                if (!local) {
                    then()
                    return@runOnUiThread
                }
                askForLocalNetwork(then)
            }
        }
    }

    /**
     * The system prompt says "Nearby devices" and nothing else, so the reason
     * comes first: a server address and a devices permission read as a mistake.
     */
    @SuppressLint("InlinedApi")
    private fun askForLocalNetwork(then: () -> Unit) {
        AlertDialog.Builder(this)
            .setTitle(R.string.local_network_title)
            .setMessage(R.string.local_network_body)
            .setPositiveButton(R.string.local_network_allow) { _, _ ->
                pendingLocalNetworkAction = then
                localNetworkPermission.launch(Manifest.permission.ACCESS_LOCAL_NETWORK)
            }
            .setNegativeButton(R.string.local_network_settings) { _, _ -> openAppSettings() }
            .setOnCancelListener { setup?.let { showLocalNetworkDenied(it) } }
            .show()
    }

    private fun showLocalNetworkDenied(binding: ViewSetupBinding) {
        showSetupMessage(binding, R.string.local_network_denied)
        binding.openSettings.isVisible = true
        binding.retry.isVisible = true
    }

    private fun openAppSettings() {
        val intent = Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS)
            .setData(Uri.parse("package:$packageName"))
        startActivity(intent)
    }

    /**
     * Android 17 blocks local-network traffic for an app that has not been
     * granted `ACCESS_LOCAL_NETWORK`, and the WebView inherits the app's state:
     * asking before the first `loadUrl` is the difference between a working app
     * and a blank page with no explanation.
     */
    @SuppressLint("InlinedApi")
    private fun localNetworkGrantMissing(): Boolean {
        if (Build.VERSION.SDK_INT < LOCAL_NETWORK_SDK) return false
        return ContextCompat.checkSelfPermission(this, Manifest.permission.ACCESS_LOCAL_NETWORK) !=
            PackageManager.PERMISSION_GRANTED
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

    /**
     * A network appearing is the one retry the user should not have to ask for.
     *
     * Registered once while the message is on screen: re-registering after every
     * failed probe would fire immediately with the network that is already there
     * and spin. The first `onAvailable` names exactly that network, so only a
     * later transition — a network that actually arrived — triggers a retry.
     */
    private fun armNetworkRetry(binding: ViewSetupBinding, url: String) {
        if (retryArmed) return

        val callback = object : ConnectivityManager.NetworkCallback() {
            private var sawCurrentNetwork = false

            override fun onAvailable(network: Network) {
                if (!sawCurrentNetwork) {
                    sawCurrentNetwork = true
                    return
                }
                runOnUiThread {
                    if (setup !== binding) return@runOnUiThread
                    binding.retry.isVisible = false
                    probeAddress(binding, url)
                }
            }
        }

        val manager = getSystemService(ConnectivityManager::class.java) ?: return
        runCatching { manager.registerDefaultNetworkCallback(callback) }
            .onSuccess {
                networkCallback = callback
                retryArmed = true
            }
    }

    private fun disarmNetworkRetry() {
        retryArmed = false
        val callback = networkCallback ?: return
        networkCallback = null
        val manager = getSystemService(ConnectivityManager::class.java) ?: return
        runCatching { manager.unregisterNetworkCallback(callback) }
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

        paintWebBackground()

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

            override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                // The page's process died (memory, or a crashed renderer). The app
                // is still here; show the same panel a failed load shows.
                if (web === binding) showLoadError(binding)
                return true
            }

            override fun onPageFinished(view: WebView, loaded: String?) {
                // The SPA has arrived: re-arm the alarms from what it handed over
                // last time, then look for a new release without blocking it.
                reminders.rearm()
                checkForUpdates()
                if (verifyAfterSignIn) reProbe(binding, url)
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

        installBridge(binding, url)

        binding.retry.setOnClickListener {
            binding.errorPanel.isVisible = false
            binding.webView.isVisible = true
            binding.webView.loadUrl(url)
        }

        binding.changeAddress.setOnClickListener {
            // The address is the session: a moved box must not keep the old one.
            clearWebState()
            showSetup(prefill = url)
        }

        val target = pendingPath?.let { path ->
            pendingPath = null
            url.trimEnd('/') + "/" + path
        } ?: url

        binding.webView.loadUrl(target)
        renderUpdate()
    }

    /**
     * The probe again, now with the cookie the wall set.
     *
     * A wall that is still there is not a failure: the form stays on screen and
     * the next navigation probes again. Only a server that stopped answering, or
     * stopped being FreshGuard, replaces the page with the error panel.
     */
    private fun reProbe(binding: ViewWebBinding, url: String) {
        io.execute {
            val result = probe.probe(url)
            runOnUiThread {
                if (web !== binding) return@runOnUiThread
                when (result) {
                    is ProbeResult.Ok -> {
                        verifyAfterSignIn = false
                        binding.errorPanel.isVisible = false
                        binding.webView.isVisible = true
                    }
                    ProbeResult.LoginWall -> Unit
                    else -> showLoadError(binding)
                }
            }
        }
    }

    /**
     * The bridge exists on the saved origin and nowhere else, and only when the
     * WebView supports both halves of the contract. Otherwise the app is exactly
     * the web app the browser serves.
     */
    private fun installBridge(binding: ViewWebBinding, url: String) {
        val bridge = ShellBridge(
            appVersion = installedVersionName(),
            capabilities = mapOf(
                NotificationsCapability.NAME to NotificationsCapability(
                    center = reminders,
                    permission = notificationPermissionBridge(),
                ),
            ),
            origin = url,
        )

        // When this returns false the SPA reads `window.freshguardShell` as
        // absent and behaves exactly like the web app it already is.
        bridgeInstaller.install(binding.webView, url, bridge)
    }

    private fun notificationPermissionBridge(): NotificationPermission = object : NotificationPermission {
        override fun granted(): Boolean = NotificationAccess.granted(this@MainActivity)

        override fun request(answer: (Boolean) -> Unit) {
            if (!NotificationAccess.gated()) {
                answer(true)
                return
            }
            pendingNotifications = answer
            notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }

    private fun showLoadError(binding: ViewWebBinding) {
        binding.errorPanel.isVisible = true
        binding.webView.isVisible = false
    }

    /**
     * Before the first byte arrives the WebView paints its own background, and
     * a `uiMode` flip does not recreate the activity to repaint the window. One
     * resolved colour, applied to both at creation and again on a flip, keeps
     * the frame and the page the same instead of a white rectangle on a dark
     * device.
     */
    private fun paintWebBackground() {
        val background = themeColor(android.R.attr.colorBackground)
        window.setBackgroundDrawable(ColorDrawable(background))
        web?.webView?.setBackgroundColor(background)
    }

    /** Resolves a theme attribute to the colour it paints right now. */
    private fun themeColor(attribute: Int): Int {
        val value = TypedValue()
        return if (theme.resolveAttribute(attribute, value, true)) value.data else Color.TRANSPARENT
    }

    private fun holdsCameraPermission(): Boolean =
        ContextCompat.checkSelfPermission(this, Manifest.permission.CAMERA) ==
            PackageManager.PERMISSION_GRANTED

    /** Cookies, web storage and the cache, so a changed address starts clean. */
    private fun clearWebState() {
        CookieManager.getInstance().removeAllCookies(null)
        CookieManager.getInstance().flush()
        WebStorage.getInstance().deleteAllData()
        web?.webView?.clearCache(true)
        web?.webView?.clearFormData()
        web?.webView?.clearHistory()
    }

    private fun teardownWeb() {
        bridgeInstaller.remove()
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

    // region updates

    private val updateActions = object : UpdateActions {
        override fun download(manifest: UpdateManifest) {
            io.execute { upgrades.download(manifest) }
        }

        override fun install(manifest: UpdateManifest, apk: File) {
            io.execute { upgrades.install(manifest, apk) }
        }

        override fun openNotes(url: String) {
            startActivity(Intent(Intent.ACTION_VIEW, url.toUri()))
        }

        override fun dismiss(ready: UpdateState.Ready?) {
            ready?.let { upgrades.discard(it.apk) }
            updateState = UpdateState.Idle
            renderUpdate()
        }
    }

    private fun checkForUpdates() {
        if (updateState is UpdateState.Downloading) return
        io.execute { upgrades.check() }
    }

    private fun showUpdate(state: UpdateState) {
        if (state is UpdateState.Idle) return
        updateState = state
        renderUpdate()
    }

    private fun renderUpdate() {
        UpdateBanner(this, updateActions).render(
            banner = setup?.updateBanner ?: web?.updateBanner,
            status = setup?.updateStatus,
            state = updateState,
        )
    }

    private fun installedVersionCode(): Int = runCatching {
        val info = packageManager.getPackageInfo(packageName, 0)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            info.longVersionCode.toInt()
        } else {
            @Suppress("DEPRECATION")
            info.versionCode
        }
    }.getOrDefault(0)

    private fun installedVersionName(): String = runCatching {
        packageManager.getPackageInfo(packageName, 0).versionName
    }.getOrNull().orEmpty()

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
        // A permission change cannot be observed, but it always involves leaving
        // the app, so resuming is where the alarms are rebuilt.
        reminders.rearm()
    }

    /**
     * `uiMode` is in the activity's handled list, so a system theme flip does not
     * recreate the activity and reload the WebView — the page re-themes itself
     * from its own `system` preference. What survives untouched is the native
     * frame, so it is repainted from the theme the flip resolved to.
     */
    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        paintWebBackground()
    }

    override fun onDestroy() {
        // A caller waiting on a permission prompt that died with this activity
        // must still get an answer rather than a promise that never settles.
        pendingNotifications?.invoke(false)
        pendingNotifications = null
        pendingLocalNetworkAction = null
        disarmNetworkRetry()
        bridgeInstaller.remove()
        teardownWeb()
        io.shutdownNow()
        super.onDestroy()
    }

    companion object {
        /** Started by the launcher shortcut; see `res/xml/shortcuts.xml`. */
        private const val ACTION_CHANGE_SERVER = "app.freshguard.shell.CHANGE_SERVER"

        /** A route the SPA opens after a notification tap. */
        const val EXTRA_PATH = "app.freshguard.shell.PATH"

        /** The rolling pointer release: a fixed tag whose one file is replaced per publish. */
        private const val MANIFEST_URL =
            "https://github.com/marcelorodrigo/freshguard/releases/download/android-latest/latest.json"

        /** API 37 is the first release that gatekeeps local-network traffic. */
        private const val LOCAL_NETWORK_SDK = 37
    }
}
