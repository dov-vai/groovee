package io.github.dovvai.groovee

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.wifi.WifiManager
import android.os.Bundle
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.webkit.WebViewAssetLoader
import io.github.dovvai.groovee.bridge.Bridge
import org.json.JSONObject
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors

/**
 * Shows the phone frontend (built into assets/web) in a WebView and passes its
 * calls to the Go bridge. All the light control is in Go; this is only the glue.
 */
class MainActivity : Activity() {
    private lateinit var webView: WebView
    private lateinit var multicastLock: WifiManager.MulticastLock

    /** Runs bridge calls off the UI thread; they may run at the same time. */
    private val calls: ExecutorService = Executors.newCachedThreadPool()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Bridge.init(filesDir.absolutePath, cacheDir.absolutePath)

        // Android drops multicast (the lights' discovery replies) unless the
        // app holds this lock.
        val wifi = applicationContext.getSystemService(WifiManager::class.java)
        multicastLock = wifi.createMulticastLock("groovee").apply { setReferenceCounted(false) }

        // Serves assets/ at https://appassets.androidplatform.net/assets/.
        val assets = WebViewAssetLoader.Builder()
            .addPathHandler("/assets/", WebViewAssetLoader.AssetsPathHandler(this))
            .build()

        webView = WebView(this).apply {
            setBackgroundColor(getColor(R.color.background))
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            // The page hides its scrollbars (mobile.html); the WebView draws
            // its own over them unless told not to.
            isVerticalScrollBarEnabled = false
            isHorizontalScrollBarEnabled = false
            webViewClient = object : WebViewClient() {
                override fun shouldInterceptRequest(
                    view: WebView,
                    request: WebResourceRequest,
                ): WebResourceResponse? = assets.shouldInterceptRequest(request.url)

                // Only the app's own pages load in here: GrooveeBridge reaches
                // the lights, so no other page may ever get it. Anything else
                // opens in the browser.
                override fun shouldOverrideUrlLoading(
                    view: WebView,
                    request: WebResourceRequest,
                ): Boolean {
                    val url = request.url
                    if (url.scheme == "https" && url.host == APP_HOST) return false
                    try {
                        startActivity(Intent(Intent.ACTION_VIEW, url))
                    } catch (_: ActivityNotFoundException) {
                        // nothing to open it with: stay put
                    }
                    return true
                }
            }
            addJavascriptInterface(JsBridge(), "GrooveeBridge")
        }

        // Edge to edge (enforced from API 35): keep the page clear of the
        // system bars, the camera cutout and, when it's up, the keyboard. The
        // padding goes on a frame around the WebView, which ignores its own;
        // the bars show the frame's dark background, so their icons are light.
        val frame = FrameLayout(this).apply {
            setBackgroundColor(getColor(R.color.background))
            addView(webView)
        }
        WindowCompat.enableEdgeToEdge(window)
        WindowInsetsControllerCompat(window, frame).apply {
            isAppearanceLightStatusBars = false
            isAppearanceLightNavigationBars = false
        }
        ViewCompat.setOnApplyWindowInsetsListener(frame) { view, insets ->
            val bars = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or
                    WindowInsetsCompat.Type.displayCutout() or
                    WindowInsetsCompat.Type.ime()
            )
            view.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            WindowInsetsCompat.CONSUMED
        }

        setContentView(frame)
        webView.loadUrl("https://$APP_HOST/assets/web/mobile.html")
    }

    override fun onResume() {
        super.onResume()
        multicastLock.acquire()
    }

    override fun onPause() {
        super.onPause()
        if (multicastLock.isHeld) multicastLock.release()
    }

    override fun onDestroy() {
        calls.shutdown()
        webView.destroy()
        super.onDestroy()
    }

    private companion object {
        /** Where WebViewAssetLoader serves the app's own files. */
        const val APP_HOST = "appassets.androidplatform.net"
    }

    /** window.GrooveeBridge: the page's way into Go (see src/mobile/bridge.ts). */
    private inner class JsBridge {
        @JavascriptInterface
        fun call(id: Int, method: String, args: String) {
            if (calls.isShutdown) return
            calls.execute {
                val (ok, payload) = try {
                    true to Bridge.call(method, args)
                } catch (e: Exception) {
                    false to (e.message ?: e.toString())
                }
                runOnUiThread {
                    if (isDestroyed) return@runOnUiThread
                    webView.evaluateJavascript(
                        "window.__grooveeReply($id, $ok, ${JSONObject.quote(payload)})",
                        null,
                    )
                }
            }
        }
    }
}
