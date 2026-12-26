package dev.kaidy.app

import android.annotation.SuppressLint
import android.app.PictureInPictureParams
import android.content.Intent
import android.content.pm.ActivityInfo
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.util.Rational
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import androidx.activity.OnBackPressedCallback
import androidx.appcompat.app.AppCompatActivity
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import java.io.BufferedReader
import java.io.File
import java.io.InputStreamReader
import java.util.concurrent.Executors
import java.util.regex.Pattern

class MainActivity : AppCompatActivity() {

    private lateinit var rootContainer: FrameLayout
    private lateinit var webView: WebView
    private lateinit var splashView: LinearLayout
    private lateinit var splashStatus: TextView

    private val executor = Executors.newSingleThreadExecutor()
    private val mainHandler = Handler(Looper.getMainLooper())

    @Volatile
    private var kaidyProcess: Process? = null

    @Volatile
    private var serverUrl: String? = null

    private var customVideoView: View? = null
    private var customViewCallback: WebChromeClient.CustomViewCallback? = null

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        window.statusBarColor = Color.parseColor("#0F1018")
        window.navigationBarColor = Color.parseColor("#0F1018")
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)

        rootContainer = FrameLayout(this).apply {
            setBackgroundColor(Color.parseColor("#0F1018"))
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT
            )
        }

        webView = WebView(this).apply {
            setBackgroundColor(Color.parseColor("#0F1018"))
            visibility = View.INVISIBLE
            layoutParams = FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT
            )
            settings.apply {
                javaScriptEnabled = true
                domStorageEnabled = true
                databaseEnabled = true
                mediaPlaybackRequiresUserGesture = false
                allowFileAccess = false
                mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
                useWideViewPort = true
                loadWithOverviewMode = true
                builtInZoomControls = false
                displayZoomControls = false
            }

            webViewClient = object : WebViewClient() {
                override fun shouldOverrideUrlLoading(
                    view: WebView?,
                    request: WebResourceRequest?
                ): Boolean {
                    val uri = request?.url ?: return false
                    val host = uri.host ?: ""
                    if (host == "127.0.0.1" || host == "localhost") {
                        return false
                    }
                    // Open external tracker/OAuth links (AniList, MAL, GitHub) in Android browser.
                    runCatching {
                        startActivity(Intent(Intent.ACTION_VIEW, uri))
                    }
                    return true
                }

                override fun onPageFinished(view: WebView?, url: String?) {
                    super.onPageFinished(view, url)
                    if (url != null && url.startsWith("http://127.0.0.1")) {
                        splashView.visibility = View.GONE
                        webView.visibility = View.VISIBLE
                    }
                }
            }

            webChromeClient = object : WebChromeClient() {
                override fun onShowCustomView(view: View?, callback: CustomViewCallback?) {
                    if (view == null) return
                    if (customVideoView != null) {
                        callback?.onCustomViewHidden()
                        return
                    }
                    customVideoView = view
                    customViewCallback = callback
                    rootContainer.addView(
                        view,
                        FrameLayout.LayoutParams(
                            FrameLayout.LayoutParams.MATCH_PARENT,
                            FrameLayout.LayoutParams.MATCH_PARENT
                        )
                    )
                    webView.visibility = View.GONE
                    requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
                    setImmersiveFullscreen(true)
                }

                override fun onHideCustomView() {
                    exitFullscreenVideo()
                }
            }
        }

        splashStatus = TextView(this).apply {
            text = "Starting Kaidy..."
            setTextColor(Color.parseColor("#9AA0BD"))
            textSize = 14f
            gravity = Gravity.CENTER
            setPadding(32, 24, 32, 0)
        }

        splashView = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            setBackgroundColor(Color.parseColor("#0F1018"))
            layoutParams = FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT
            )
            addView(TextView(this@MainActivity).apply {
                text = "KAIDY"
                setTextColor(Color.parseColor("#9B6DFF"))
                textSize = 30f
                letterSpacing = 0.14f
                gravity = Gravity.CENTER
                setPadding(0, 0, 0, 24)
            })
            addView(ProgressBar(this@MainActivity).apply {
                isIndeterminate = true
            })
            addView(splashStatus)
        }

        rootContainer.addView(webView)
        rootContainer.addView(splashView)
        setContentView(rootContainer)

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (customVideoView != null) {
                    exitFullscreenVideo()
                } else if (webView.canGoBack()) {
                    webView.goBack()
                } else {
                    moveTaskToBack(true)
                }
            }
        })

        startKaidyBackend()
    }

    override fun onUserLeaveHint() {
        super.onUserLeaveHint()
        if (customVideoView != null && Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            runCatching {
                val params = PictureInPictureParams.Builder()
                    .setAspectRatio(Rational(16, 9))
                    .build()
                enterPictureInPictureMode(params)
            }
        }
    }

    override fun onResume() {
        super.onResume()
        val proc = kaidyProcess
        if (proc != null && !proc.isAlive) {
            serverUrl = null
            splashView.visibility = View.VISIBLE
            splashStatus.text = "Reconnecting Kaidy..."
            startKaidyBackend()
        }
    }

    override fun onDestroy() {
        stopKaidyBackend()
        webView.destroy()
        executor.shutdownNow()
        super.onDestroy()
    }

    private fun exitFullscreenVideo() {
        val v = customVideoView ?: return
        rootContainer.removeView(v)
        customVideoView = null
        customViewCallback?.onCustomViewHidden()
        customViewCallback = null
        webView.visibility = View.VISIBLE
        requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        setImmersiveFullscreen(false)
    }

    private fun setImmersiveFullscreen(enabled: Boolean) {
        WindowCompat.setDecorFitsSystemWindows(window, !enabled)
        val controller = WindowInsetsControllerCompat(window, rootContainer)
        if (enabled) {
            controller.hide(WindowInsetsCompat.Type.systemBars())
            controller.systemBarsBehavior =
                WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        } else {
            controller.show(WindowInsetsCompat.Type.systemBars())
        }
    }

    private fun seedDefaultConfig(configDir: File, dataDir: File, downloadDir: File) {
        val kaidyCfgDir = File(configDir, "kaidy").apply { mkdirs() }
        dataDir.mkdirs()
        downloadDir.mkdirs()
        val conf = File(kaidyCfgDir, "kaidy.conf")
        val migMarker = File(kaidyCfgDir, ".android_defaults_v2")
        if (!conf.exists()) {
            conf.writeText(
                """
                Player=mpv
                SubOrDub=sub
                StreamQuality=720p
                Theme=kaidy
                DefaultMode=web
                TrackingRemote=none
                PrivateTrackingRemote=none
                DiscordPresence=false
                HideMatureContent=false
                HideRestrictedCovers=false
                CheckUpdates=false
                ImageProtocol=off
                SetupCompleted=true
                StoragePath=${dataDir.absolutePath}
                DownloadDir=${downloadDir.absolutePath}
                """.trimIndent() + "\n"
            )
            migMarker.writeText("1\n")
        } else if (!migMarker.exists()) {
            val lines = conf.readLines().toMutableList()
            fun setKey(key: String, value: String) {
                val idx = lines.indexOfFirst { it.trimStart().startsWith("$key=") }
                if (idx >= 0) lines[idx] = "$key=$value" else lines.add("$key=$value")
            }
            setKey("HideMatureContent", "false")
            setKey("HideRestrictedCovers", "false")
            setKey("DiscordPresence", "false")
            conf.writeText(lines.joinToString("\n") + "\n")
            migMarker.writeText("1\n")
        }
    }

    private fun startKaidyBackend() {
        executor.execute {
            try {
                val bin = File(applicationInfo.nativeLibraryDir, "libkaidy.so")
                if (!bin.exists()) {
                    mainHandler.post {
                        splashStatus.text = "Kaidy engine missing (${bin.absolutePath})"
                    }
                    return@execute
                }

                val cfgDir = File(filesDir, "config")
                val dataDir = File(filesDir, "data/kaidy")
                val dlDir = File(filesDir, "downloads")
                seedDefaultConfig(cfgDir, dataDir, dlDir)

                val pb = ProcessBuilder(
                    bin.absolutePath,
                    "-web",
                    "-web-window", "none",
                    "-no-discord"
                )
                pb.redirectErrorStream(true)
                pb.directory(filesDir)
                pb.environment().apply {
                    put("KAIDY_ANDROID", "1")
                    put("HOME", filesDir.absolutePath)
                    put("XDG_CONFIG_HOME", cfgDir.absolutePath)
                    put("XDG_DATA_HOME", File(filesDir, "data").absolutePath)
                    put("XDG_CACHE_HOME", cacheDir.absolutePath)
                    put("XDG_STATE_HOME", File(filesDir, "state").apply { mkdirs() }.absolutePath)
                    put("TMPDIR", cacheDir.absolutePath)
                }

                val proc = pb.start()
                kaidyProcess = proc

                val urlPattern = Pattern.compile("(http://127\\.0\\.0\\.1:\\d+)")
                val reader = BufferedReader(InputStreamReader(proc.inputStream))
                var loaded = false
                var line: String?
                while (reader.readLine().also { line = it } != null) {
                    val txt = line ?: continue
                    val m = urlPattern.matcher(txt)
                    if (!loaded && m.find()) {
                        val url = m.group(1)
                        serverUrl = url
                        loaded = true
                        mainHandler.post {
                            splashStatus.text = "Loading Kaidy..."
                            if (url != null) webView.loadUrl(url)
                        }
                    }
                }

                val code = runCatching { proc.waitFor() }.getOrDefault(-1)
                if (code == 0 && loaded && !isFinishing) {
                    // User tapped Quit inside Kaidy Web UI.
                    mainHandler.post { finishAndRemoveTask() }
                } else if (!loaded && !isFinishing) {
                    mainHandler.post {
                        splashStatus.text = "Kaidy exited early (code $code). Tap to retry."
                        splashView.setOnClickListener {
                            splashView.setOnClickListener(null)
                            splashStatus.text = "Starting Kaidy..."
                            startKaidyBackend()
                        }
                    }
                }
            } catch (e: Exception) {
                mainHandler.post {
                    splashStatus.text = "Failed to start Kaidy: ${e.message}"
                }
            }
        }
    }

    private fun stopKaidyBackend() {
        val proc = kaidyProcess
        kaidyProcess = null
        if (proc != null && proc.isAlive) {
            runCatching { proc.destroy() }
        }
    }
}
