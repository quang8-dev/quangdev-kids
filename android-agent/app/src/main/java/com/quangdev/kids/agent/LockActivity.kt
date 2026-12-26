package com.quangdev.kids.agent

import android.app.Activity
import android.content.Intent
import android.graphics.Color
import android.net.Uri
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.view.Gravity
import android.view.ViewGroup
import android.widget.Button
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast

/**
 * Màn hình khóa toàn thiết bị.
 * Hiện lý do khóa, thời gian còn lại và bàn phím PIN cho bố mẹ
 * (bấm được bằng tay lẫn điều khiển TV — mọi phím đều focusable).
 * PIN kiểm tra offline bằng pin_hash máy chủ đã gửi ở lần đồng bộ trước.
 * Nhập đúng: mở tạm 15 phút (toàn thiết bị, hoặc chỉ ứng dụng bị khóa).
 */
class LockActivity : Activity() {

    private var reason = ""
    private var targetPackage = ""
    private val pin = StringBuilder()
    private lateinit var pinDots: TextView
    private lateinit var infoText: TextView

    private val handler = Handler(Looper.getMainLooper())
    private val pollRunnable = object : Runnable {
        override fun run() {
            if (shouldUnlockNow()) {
                finish()
                return
            }
            refreshInfo()
            handler.postDelayed(this, 2_000)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        readIntent(intent)
        buildUi()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        readIntent(intent)
        refreshInfo()
    }

    override fun onResume() {
        super.onResume()
        refreshInfo()
        handler.removeCallbacks(pollRunnable)
        handler.postDelayed(pollRunnable, 2_000)
    }

    override fun onPause() {
        handler.removeCallbacks(pollRunnable)
        super.onPause()
    }

    /** Không cho thoát màn hình khóa bằng nút Back / điều khiển TV. */
    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        Toast.makeText(
            this,
            "Thiết bị đang được bố mẹ khóa. Bố mẹ nhập PIN để mở.",
            Toast.LENGTH_SHORT
        ).show()
    }

    private fun readIntent(intent: Intent?) {
        reason = intent?.getStringExtra(EXTRA_REASON) ?: ""
        targetPackage = intent?.getStringExtra(EXTRA_TARGET_PACKAGE) ?: ""
        if (targetPackage.isEmpty()) targetPackage = Prefs.lockTargetPackage(this)
    }

    /** Tự tắt màn hình khóa khi bố mẹ mở từ máy chủ hoặc hết hạn khóa ứng dụng. */
    private fun shouldUnlockNow(): Boolean {
        if (targetPackage.isNotEmpty() && Prefs.isTempUnlocked(this, targetPackage)) return true
        if (Prefs.isTempUnlocked(this, "")) return true
        val globalLocked = Prefs.serverLocked(this) || Prefs.manualLocked(this)
        if (globalLocked) return false
        if (targetPackage.isEmpty()) return true
        val rule = Prefs.appRules(this).firstOrNull { it.packageName == targetPackage }
        return rule == null || (!rule.blocked && rule.mode != "cam")
    }

    private fun buildUi() {
        val scroll = ScrollView(this).apply { setBackgroundColor(Ui.NAVY_DARK) }
        val column = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            val pad = Ui.dp(this@LockActivity, 24)
            setPadding(pad, pad, pad, pad)
        }
        scroll.addView(
            column,
            ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT
            )
        )

        column.addView(
            Ui.centerText(this, "🔒", 44f, Color.WHITE)
        )
        column.addView(
            Ui.centerText(this, "QuangDev Kids đã khóa thiết bị", 26f, Color.WHITE).apply {
                setTypeface(typeface, android.graphics.Typeface.BOLD)
                setPadding(0, Ui.dp(this@LockActivity, 8), 0, 0)
            }
        )
        infoText = Ui.centerText(this, "", 17f, Color.parseColor("#D7E3F2")).apply {
            setPadding(0, Ui.dp(this@LockActivity, 12), 0, Ui.dp(this@LockActivity, 8))
        }
        column.addView(infoText)

        column.addView(
            Ui.centerText(this, "Bố mẹ nhập PIN để mở khóa", 16f, Ui.ACCENT)
        )
        pinDots = Ui.centerText(this, "○ ○ ○ ○", 30f, Color.WHITE).apply {
            setPadding(0, Ui.dp(this@LockActivity, 8), 0, Ui.dp(this@LockActivity, 12))
        }
        column.addView(pinDots)

        // Bàn phím số: dùng được bằng cảm ứng và điều khiển TV.
        val keys = listOf(
            listOf("1", "2", "3"),
            listOf("4", "5", "6"),
            listOf("7", "8", "9"),
            listOf("Xóa", "0", "Mở khóa")
        )
        for (row in keys) {
            val rowLayout = LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT
                )
            }
            for (key in row) {
                rowLayout.addView(pinKeyButton(key))
            }
            column.addView(rowLayout)
        }

        column.addView(Ui.spacer(this, 14))
        column.addView(
            Ui.secondaryButton(this, "📞 Gọi khẩn cấp") {
                try {
                    startActivity(
                        Intent(Intent.ACTION_DIAL, Uri.parse("tel:112")).apply {
                            flags = Intent.FLAG_ACTIVITY_NEW_TASK
                        }
                    )
                } catch (e: Exception) {
                    Toast.makeText(this, "Thiết bị không có ứng dụng gọi điện.", Toast.LENGTH_SHORT)
                        .show()
                }
            }
        )
        column.addView(
            Ui.secondaryButton(this, "⚙ Cài đặt hệ thống (cần PIN bố mẹ)") {
                if (verifyPin()) {
                    grantUnlock()
                    try {
                        startActivity(Intent(Settings.ACTION_SETTINGS).apply {
                            flags = Intent.FLAG_ACTIVITY_NEW_TASK
                        })
                    } catch (e: Exception) {
                        Toast.makeText(this, "Không mở được Cài đặt.", Toast.LENGTH_SHORT).show()
                    }
                    finish()
                } else {
                    pinWrong()
                }
            }
        )
        column.addView(
            Ui.centerText(
                this,
                "Ứng dụng danh sách trắng và gọi khẩn cấp vẫn dùng được.\n" +
                    "QuangDev Kids không đọc tin nhắn, danh bạ hay nội dung của bé.",
                13f,
                Color.parseColor("#9FB4CC")
            ).apply { setPadding(0, Ui.dp(this@LockActivity, 16), 0, 0) }
        )

        setContentView(scroll)
        refreshInfo()
    }

    private fun pinKeyButton(key: String): Button {
        val isAction = key == "Mở khóa"
        return Button(this).apply {
            text = key
            textSize = (if (isAction) 16f else 22f) * Ui.fontScale(this@LockActivity)
            setTextColor(if (isAction) Ui.NAVY_DARK else Color.WHITE)
            setTypeface(typeface, android.graphics.Typeface.BOLD)
            background = android.graphics.drawable.GradientDrawable().apply {
                shape = android.graphics.drawable.GradientDrawable.RECTANGLE
                cornerRadius = Ui.dp(this@LockActivity, 12).toFloat()
                setColor(if (isAction) Ui.ACCENT else Ui.NAVY)
                setStroke(Ui.dp(this@LockActivity, 2), Color.parseColor("#33517A"))
            }
            isFocusable = true
            isFocusableInTouchMode = false
            layoutParams = LinearLayout.LayoutParams(
                0,
                Ui.dp(this@LockActivity, 62),
                1f
            ).apply {
                val m = Ui.dp(this@LockActivity, 5)
                setMargins(m, m, m, m)
            }
            setOnClickListener {
                when (key) {
                    "Xóa" -> {
                        if (pin.isNotEmpty()) pin.deleteCharAt(pin.length - 1)
                        refreshPinDots()
                    }
                    "Mở khóa" -> tryUnlock()
                    else -> {
                        if (pin.length < 12) pin.append(key)
                        refreshPinDots()
                    }
                }
            }
        }
    }

    private fun refreshPinDots() {
        pinDots.text = if (pin.isEmpty()) {
            "○ ○ ○ ○"
        } else {
            "● ".repeat(pin.length).trim()
        }
    }

    private fun refreshInfo() {
        val sb = StringBuilder()
        if (reason.isNotEmpty()) sb.append(reason)
        val remain = Prefs.remainMin(this)
        val used = Prefs.usedMin(this)
        val limit = Prefs.limitMin(this)
        if (limit > 0) {
            if (sb.isNotEmpty()) sb.append("\n\n")
            sb.append("Hôm nay đã dùng $used/$limit phút")
            if (remain >= 0) sb.append(" • còn $remain phút")
        } else if (remain >= 0) {
            if (sb.isNotEmpty()) sb.append("\n\n")
            sb.append("Thời gian còn lại hôm nay: $remain phút")
        }
        val kid = Prefs.kidName(this)
        if (kid.isNotEmpty()) {
            if (sb.isNotEmpty()) sb.append("\n")
            sb.append("Bé: $kid")
        }
        infoText.text = sb.toString()
    }

    private fun verifyPin(): Boolean {
        val hash = Prefs.pinHash(this)
        if (hash.isEmpty()) {
            Toast.makeText(
                this,
                "Chưa đồng bộ được với máy chủ nên chưa kiểm tra PIN offline được. " +
                    "Hãy mở QuangDev Kids trên laptop và kiểm tra mạng Wi-Fi nhà.",
                Toast.LENGTH_LONG
            ).show()
            return false
        }
        return PinHelper.verify(pin.toString(), hash)
    }

    private fun grantUnlock() {
        // Khóa riêng một ứng dụng -> chỉ mở ứng dụng đó; khóa toàn thiết bị -> mở tất cả.
        Prefs.grantTempUnlock(this, targetPackage, AgentService.TEMP_UNLOCK_MINUTES)
        Prefs.setManualLocked(this, false)
    }

    private fun pinWrong() {
        pin.setLength(0)
        refreshPinDots()
        Toast.makeText(this, "PIN chưa đúng. Bố mẹ thử lại nhé.", Toast.LENGTH_SHORT).show()
    }

    private fun tryUnlock() {
        if (pin.isEmpty()) {
            Toast.makeText(this, "Hãy nhập PIN bố mẹ trước.", Toast.LENGTH_SHORT).show()
            return
        }
        if (verifyPin()) {
            grantUnlock()
            Toast.makeText(
                this,
                "Đã mở khóa tạm ${AgentService.TEMP_UNLOCK_MINUTES} phút.",
                Toast.LENGTH_SHORT
            ).show()
            finish()
        } else if (Prefs.pinHash(this).isNotEmpty()) {
            pinWrong()
        }
    }

    companion object {
        const val EXTRA_REASON = "reason"
        const val EXTRA_TARGET_PACKAGE = "target_package"
    }
}
