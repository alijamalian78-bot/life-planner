package ir.planner.app

import android.Manifest
import android.annotation.SuppressLint
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.webkit.CookieManager
import android.webkit.JavascriptInterface
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.TextView
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import com.chaquo.python.Python
import com.chaquo.python.android.AndroidPlatform
import kotlin.concurrent.thread

/** Shows the Flask site (running inside this app through Chaquopy) in a WebView. */
class MainActivity : AppCompatActivity() {

    private lateinit var web: WebView
    private lateinit var status: TextView
    private var base: String? = null
    private var fileCallback: ValueCallback<Array<Uri>>? = null

    private val pickFile = registerForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        fileCallback?.onReceiveValue(if (uri != null) arrayOf(uri) else null)
        fileCallback = null
    }
    private val askNotifications = registerForActivityResult(ActivityResultContracts.RequestPermission()) { }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        status = TextView(this).apply {
            text = getString(R.string.starting)
            textSize = 16f
            setTextColor(0xFFFFFFFF.toInt())
            gravity = android.view.Gravity.CENTER
        }
        web = WebView(this)
        setContentView(android.widget.FrameLayout(this).apply {
            addView(web)
            addView(status, android.widget.FrameLayout.LayoutParams(-1, -1))
        })
        createChannel()
        setupWebView()

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (web.canGoBack()) web.goBack() else finish()
            }
        })

        // Python (and the first database migration) must not run on the UI thread.
        thread(name = "start-python") {
            try {
                if (!Python.isStarted()) Python.start(AndroidPlatform(this))
                val port = Python.getInstance().getModule("android_main")
                    .callAttr("start", filesDir.absolutePath, PREFERRED_PORT).toInt()
                base = "http://127.0.0.1:$port"
                runOnUiThread {
                    status.visibility = android.view.View.GONE
                    web.loadUrl(intent?.getStringExtra(EXTRA_URL)?.let { base + it } ?: "$base/")
                }
            } catch (e: Throwable) {
                runOnUiThread { status.text = getString(R.string.start_failed) + "\n" + e.message }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        val path = intent.getStringExtra(EXTRA_URL)
        if (path != null && base != null) web.loadUrl(base + path)
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun setupWebView() {
        web.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true                  // localStorage (notification de-duplication)
            allowFileAccess = false
            allowContentAccess = false
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            cacheMode = WebSettings.LOAD_DEFAULT
        }
        CookieManager.getInstance().setAcceptCookie(true)
        web.setBackgroundColor(0xFF070B14.toInt())

        web.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                val url = request.url
                val mine = base?.let { url.toString().startsWith(it) } ?: false
                if (mine) return false
                // Anything that is not our own in-app server opens outside, so the JS bridge is never exposed to other sites.
                runCatching { startActivity(Intent(Intent.ACTION_VIEW, url)) }
                return true
            }
        }
        web.webChromeClient = object : WebChromeClient() {
            override fun onShowFileChooser(
                v: WebView, cb: ValueCallback<Array<Uri>>, params: FileChooserParams
            ): Boolean {
                fileCallback?.onReceiveValue(null)
                fileCallback = cb
                pickFile.launch("image/*")
                return true
            }
        }
        web.addJavascriptInterface(Bridge(), "AndroidBridge")
    }

    override fun onPause() {
        super.onPause()
        CookieManager.getInstance().flush()           // keep the login across app restarts
    }

    override fun onDestroy() {
        web.destroy()
        super.onDestroy()
    }

    // ---------------------------------------------------------------- notifications
    private fun createChannel() {
        if (Build.VERSION.SDK_INT >= 26) {
            val ch = NotificationChannel(CHANNEL, getString(R.string.channel_name), NotificationManager.IMPORTANCE_HIGH)
            getSystemService(NotificationManager::class.java).createNotificationChannel(ch)
        }
    }

    private fun hasNotificationPermission(): Boolean =
        Build.VERSION.SDK_INT < 33 ||
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED

    /** Called from the page's JavaScript (static/app.js) as window.AndroidBridge. */
    inner class Bridge {
        @JavascriptInterface
        fun hasPermission(): Boolean = hasNotificationPermission() && NotificationManagerCompat.from(this@MainActivity).areNotificationsEnabled()

        @JavascriptInterface
        fun requestPermission() {
            runOnUiThread {
                if (Build.VERSION.SDK_INT >= 33) askNotifications.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }

        @JavascriptInterface
        fun notify(id: String, title: String, body: String, url: String) {
            if (!hasPermission()) return
            // only paths of our own site are accepted from the page
            val path = if (url.startsWith("/") && !url.startsWith("//")) url else "/notifications"
            val open = Intent(this@MainActivity, MainActivity::class.java)
                .putExtra(EXTRA_URL, path)
                .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            val pi = PendingIntent.getActivity(
                this@MainActivity, id.hashCode(), open, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )
            val n = NotificationCompat.Builder(this@MainActivity, CHANNEL)
                .setSmallIcon(android.R.drawable.ic_popup_reminder)
                .setContentTitle(title)
                .setContentText(body)
                .setStyle(NotificationCompat.BigTextStyle().bigText(body))
                .setAutoCancel(true)
                .setContentIntent(pi)
                .build()
            NotificationManagerCompat.from(this@MainActivity).notify(id.hashCode(), n)
        }
    }

    companion object {
        private const val CHANNEL = "reminders"
        private const val EXTRA_URL = "url"
        private const val PREFERRED_PORT = 38417
    }
}
