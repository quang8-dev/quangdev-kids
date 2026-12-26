package com.quangdev.kids.agent

import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.text.InputType
import android.view.View
import android.widget.EditText
import android.widget.TextView
import android.widget.Toast
import java.util.concurrent.Executors

/**
 * Màn hình ghép nối với máy chủ QuangDev Kids trên laptop bố mẹ.
 * Bố mẹ nhập địa chỉ máy chủ (ví dụ 192.168.1.10 hoặc http://192.168.1.10:8795)
 * + mã ghép nối 6-8 ký tự hiện trên laptop, đặt tên thiết bị.
 * Hỗ trợ mở link QR dạng quangdevkids://pair?server=...&code=...
 * (quét bằng app camera rồi mở link) và dán nội dung QR từ bộ nhớ tạm.
 */
class PairActivity : Activity() {

    private lateinit var serverInput: EditText
    private lateinit var codeInput: EditText
    private lateinit var nameInput: EditText
    private lateinit var statusText: TextView
    private lateinit var pairButton: View
    private val executor = Executors.newSingleThreadExecutor()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        buildUi()
        handleDeepLink(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleDeepLink(intent)
    }

    override fun onDestroy() {
        executor.shutdownNow()
        super.onDestroy()
    }

    private fun buildUi() {
        val (scroll, column) = Ui.rootScroll(this)
        column.addView(Ui.title(this, "Ghép nối QuangDev Kids"))
        column.addView(
            Ui.body(
                this,
                "Trên laptop, mở QuangDev Kids và tạo mã ghép nối cho bé. " +
                    "Nhập địa chỉ máy chủ cùng mã đó vào đây.",
                Ui.TEXT_MUTED
            )
        )

        val card = Ui.card(this)
        card.addView(Ui.heading(this, "Địa chỉ máy chủ (laptop của bố mẹ)"))
        serverInput = Ui.input(
            this,
            hint = "Ví dụ: 192.168.1.10 hoặc http://192.168.1.10:8795",
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI,
            initial = Prefs.serverUrl(this)
        )
        card.addView(serverInput)
        card.addView(
            Ui.body(
                this,
                "Thiết bị này và laptop phải cùng mạng Wi-Fi nhà. " +
                    "Nếu không nhập cổng, ứng dụng tự dùng cổng 8795.",
                Ui.TEXT_MUTED
            )
        )

        card.addView(Ui.heading(this, "Mã ghép nối (6-8 ký tự)"))
        codeInput = Ui.input(
            this,
            hint = "Ví dụ: A1B2C3",
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_CAP_CHARACTERS
        )
        card.addView(codeInput)

        card.addView(Ui.heading(this, "Tên thiết bị này"))
        nameInput = Ui.input(
            this,
            hint = "Ví dụ: Điện thoại của bé, TV phòng khách",
            initial = Prefs.deviceName(this).ifEmpty { defaultDeviceName() }
        )
        card.addView(nameInput)

        statusText = Ui.body(this, "", Ui.WARN_RED)
        card.addView(statusText)

        pairButton = Ui.primaryButton(this, "Ghép nối") { doPair() }
        card.addView(pairButton)
        card.addView(
            Ui.secondaryButton(this, "Dán nội dung QR đã sao chép") { pasteQrContent() }
        )
        column.addView(card)

        column.addView(
            Ui.body(
                this,
                "Riêng tư: QuangDev Kids chỉ gửi tên ứng dụng, thời gian sử dụng, " +
                    "trạng thái mạng (VPN/DNS/loại mạng) và vị trí khi bố mẹ bật. " +
                    "Không đọc tin nhắn, danh bạ hay nội dung của bé.",
                Ui.TEXT_MUTED
            )
        )
        if (Prefs.isPaired(this)) {
            column.addView(
                Ui.secondaryButton(this, "Quay lại màn hình chính (đã ghép nối)") {
                    startActivity(Intent(this, MainActivity::class.java))
                    finish()
                }
            )
        }
        setContentView(scroll)
    }

    private fun defaultDeviceName(): String {
        val model = listOf(Build.MANUFACTURER, Build.MODEL)
            .filter { it.isNotBlank() }
            .joinToString(" ")
        return if (Ui.isTv(this)) "TV $model" else model
    }

    /** quangdevkids://pair?server=http://192.168.1.10:8795&code=A1B2C3 */
    private fun handleDeepLink(intent: Intent?) {
        val data: Uri = intent?.data ?: return
        if (data.scheme != "quangdevkids") return
        data.getQueryParameter("server")?.let { serverInput.setText(it) }
        data.getQueryParameter("code")?.let { codeInput.setText(it.uppercase()) }
        statusText.setTextColor(Ui.OK_GREEN)
        statusText.text = "Đã nhận thông tin từ mã QR. Kiểm tra lại rồi bấm Ghép nối."
    }

    private fun pasteQrContent() {
        val clipboard = getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        val clip: ClipData? = clipboard?.primaryClip
        val text = if (clip != null && clip.itemCount > 0) {
            clip.getItemAt(0).coerceToText(this)?.toString()?.trim() ?: ""
        } else {
            ""
        }
        if (text.isEmpty()) {
            Toast.makeText(this, "Bộ nhớ tạm đang trống.", Toast.LENGTH_SHORT).show()
            return
        }
        if (text.startsWith("quangdevkids://")) {
            handleDeepLink(Intent(Intent.ACTION_VIEW, Uri.parse(text)))
        } else {
            // Có thể bố mẹ chỉ sao chép mã ghép nối.
            codeInput.setText(text.uppercase())
            Toast.makeText(this, "Đã dán mã ghép nối.", Toast.LENGTH_SHORT).show()
        }
    }

    private fun doPair() {
        val serverRaw = serverInput.text.toString()
        val code = codeInput.text.toString().trim().uppercase()
        val name = nameInput.text.toString().trim().ifEmpty { defaultDeviceName() }

        // Bố mẹ dán cả link QR vào ô mã: tự tách server + code.
        if (code.startsWith("QUANGDEVKIDS://")) {
            handleDeepLink(Intent(Intent.ACTION_VIEW, Uri.parse(code.lowercase())))
            return
        }
        val serverUrl = ApiClient.normalizeServerUrl(serverRaw)
        when {
            serverUrl.isEmpty() -> {
                showError("Hãy nhập địa chỉ máy chủ (IP của laptop).")
                return
            }
            code.length !in 6..8 -> {
                showError("Mã ghép nối gồm 6-8 ký tự, hiện trên laptop của bố mẹ.")
                return
            }
        }

        pairButton.isEnabled = false
        statusText.setTextColor(Ui.TEXT_MUTED)
        statusText.text = "Đang ghép nối với $serverUrl ..."
        val platform = if (Ui.isTv(this)) "android-tv" else "android"
        val model = listOf(Build.MANUFACTURER, Build.MODEL)
            .filter { it.isNotBlank() }.joinToString(" ")
        val mac = NetInfo.wifiMac(this)
        val appContext = applicationContext

        executor.execute {
            try {
                val result = ApiClient.pair(
                    serverUrl = serverUrl,
                    code = code,
                    name = name,
                    platform = platform,
                    model = model,
                    appVersion = APP_VERSION,
                    mac = mac
                )
                Prefs.savePairing(
                    context = appContext,
                    serverUrl = serverUrl,
                    agentId = result.agentId,
                    token = result.token,
                    kidId = result.kidId,
                    kidName = result.kidName,
                    deviceName = name
                )
                runOnUiThread {
                    Toast.makeText(
                        this,
                        "Ghép nối thành công" +
                            if (result.kidName.isNotEmpty()) " cho bé ${result.kidName}" else "",
                        Toast.LENGTH_LONG
                    ).show()
                    AgentService.start(this)
                    AgentService.syncNow(this)
                    startActivity(
                        Intent(this, MainActivity::class.java).apply {
                            flags = Intent.FLAG_ACTIVITY_NEW_TASK or
                                Intent.FLAG_ACTIVITY_CLEAR_TASK
                        }
                    )
                    finish()
                }
            } catch (e: Exception) {
                runOnUiThread {
                    pairButton.isEnabled = true
                    showError(e.message ?: "Ghép nối thất bại.")
                }
            }
        }
    }

    private fun showError(message: String) {
        statusText.setTextColor(Ui.WARN_RED)
        statusText.text = message
    }

    companion object {
        const val APP_VERSION = "0.5"
    }
}
