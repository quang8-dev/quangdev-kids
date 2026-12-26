package com.quangdev.kids.agent

import android.Manifest
import android.app.Activity
import android.app.AlertDialog
import android.app.admin.DevicePolicyManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.provider.Settings
import android.text.InputType
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.Toast
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * Màn hình chính: trạng thái bảo vệ + hướng dẫn cấp quyền từng bước.
 * Dùng được bằng cảm ứng và điều khiển TV (nút focusable, chữ lớn).
 */
class MainActivity : Activity() {

    private lateinit var column: LinearLayout

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (!Prefs.isPaired(this)) {
            startActivity(Intent(this, PairActivity::class.java))
            finish()
            return
        }
        AgentService.start(this)
        val (scroll, col) = Ui.rootScroll(this)
        column = col
        setContentView(scroll)
    }

    override fun onResume() {
        super.onResume()
        if (::column.isInitialized) render()
    }

    // --------------------------------------------------------------- render

    private fun render() {
        column.removeAllViews()
        column.addView(Ui.title(this, "QuangDev Kids"))
        column.addView(
            Ui.body(this, "Đang bảo vệ thiết bị này cho bố mẹ quản lý thời gian chơi.", Ui.TEXT_MUTED)
        )

        renderStatusCard()
        renderPermissionsCard()
        renderActionsCard()
        renderPrivacyCard()
    }

    private fun renderStatusCard() {
        val card = Ui.card(this)
        card.addView(Ui.heading(this, "Trạng thái"))
        val kid = Prefs.kidName(this)
        if (kid.isNotEmpty()) card.addView(Ui.body(this, "Bé: $kid"))
        val device = Prefs.deviceName(this)
        if (device.isNotEmpty()) card.addView(Ui.body(this, "Thiết bị: $device"))
        card.addView(Ui.body(this, "Máy chủ: ${Prefs.serverUrl(this)}"))

        val locked = Prefs.serverLocked(this) || Prefs.manualLocked(this)
        if (locked) {
            val reason = Prefs.lockReason(this)
            card.addView(
                Ui.statusLine(this, false, "Đang khóa" + if (reason.isNotEmpty()) ": $reason" else "")
            )
        } else {
            val remain = Prefs.remainMin(this)
            val limit = Prefs.limitMin(this)
            val used = Prefs.usedMin(this)
            val text = when {
                limit > 0 -> "Hôm nay đã dùng $used/$limit phút" +
                    if (remain >= 0) ", còn $remain phút" else ""
                remain >= 0 -> "Còn $remain phút chơi hôm nay"
                else -> "Chưa có giới hạn thời gian hôm nay"
            }
            card.addView(Ui.statusLine(this, true, text))
        }

        if (Prefs.locationEnabled(this)) {
            card.addView(
                Ui.body(
                    this,
                    "📍 Bố mẹ đang xem vị trí thiết bị này (bố mẹ đã bật trên máy chủ).",
                    Ui.WARN_RED
                )
            )
        } else {
            card.addView(Ui.body(this, "Vị trí: đang tắt (mặc định).", Ui.TEXT_MUTED))
        }

        val lastSync = Prefs.lastSyncAt(this)
        if (lastSync > 0) {
            val fmt = SimpleDateFormat("HH:mm:ss dd/MM/yyyy", Locale("vi", "VN"))
            card.addView(Ui.body(this, "Đồng bộ gần nhất: ${fmt.format(Date(lastSync))}", Ui.TEXT_MUTED))
        }
        val error = Prefs.lastSyncError(this)
        if (error.isNotEmpty()) {
            card.addView(Ui.body(this, "Lỗi đồng bộ: $error", Ui.WARN_RED))
        }
        val message = Prefs.lastMessage(this)
        if (message.isNotEmpty()) {
            card.addView(Ui.body(this, "Tin nhắn từ bố mẹ: $message"))
        }
        card.addView(Ui.primaryButton(this, "Đồng bộ ngay") {
            AgentService.syncNow(this)
            Toast.makeText(this, "Đang đồng bộ với máy chủ...", Toast.LENGTH_SHORT).show()
            column.postDelayed({ render() }, 2_500)
        })
        column.addView(card)
    }

    private fun renderPermissionsCard() {
        val card = Ui.card(this)
        card.addView(Ui.heading(this, "Quyền cần cấp (làm từng bước)"))
        card.addView(
            Ui.body(
                this,
                "Bố mẹ bấm từng nút bên dưới, bật quyền cho QuangDev Kids trong " +
                    "Cài đặt rồi quay lại đây. Dấu ✓ là đã xong.",
                Ui.TEXT_MUTED
            )
        )

        // 1. Hiển thị trên ứng dụng khác (màn hình khóa)
        val overlayOk = Settings.canDrawOverlays(this)
        card.addView(Ui.statusLine(this, overlayOk, "1. Hiển thị trên ứng dụng khác (để hiện màn hình khóa)"))
        if (!overlayOk) {
            card.addView(Ui.secondaryButton(this, "Cấp quyền hiển thị trên ứng dụng khác") {
                openSettings(
                    Intent(
                        Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
                        Uri.parse("package:$packageName")
                    )
                )
            })
        }

        // 2. Truy cập dữ liệu sử dụng
        val usageOk = UsageHelper.hasUsageAccess(this)
        card.addView(Ui.statusLine(this, usageOk, "2. Truy cập dữ liệu sử dụng (để giới hạn từng ứng dụng)"))
        if (!usageOk) {
            card.addView(
                Ui.body(
                    this,
                    "Trong Cài đặt: tìm \"QuangDev Kids\" trong danh sách, bật " +
                        "\"Cho phép truy cập dữ liệu sử dụng\". Trên TV: Cài đặt → " +
                        "Ứng dụng → Quyền truy cập đặc biệt → Truy cập dữ liệu sử dụng.",
                    Ui.TEXT_MUTED
                )
            )
            card.addView(Ui.secondaryButton(this, "Mở cài đặt truy cập dữ liệu sử dụng") {
                openSettings(Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS))
            })
        }

        // 3. Quản trị thiết bị (chống gỡ)
        val adminOk = isDeviceAdminActive()
        card.addView(Ui.statusLine(this, adminOk, "3. Quản trị thiết bị (chống gỡ khi chưa nhập PIN)"))
        if (!adminOk) {
            card.addView(Ui.secondaryButton(this, "Bật quản trị thiết bị") {
                val intent = Intent(DevicePolicyManager.ACTION_ADD_DEVICE_ADMIN).apply {
                    putExtra(
                        DevicePolicyManager.EXTRA_DEVICE_ADMIN,
                        QdkDeviceAdminReceiver.component(this@MainActivity)
                    )
                    putExtra(
                        DevicePolicyManager.EXTRA_ADD_EXPLANATION,
                        "Giúp bố mẹ khóa thiết bị theo lịch và chống gỡ QuangDev Kids " +
                            "khi chưa nhập PIN bố mẹ."
                    )
                }
                openSettings(intent)
            })
        }

        // 4. Thông báo (Android 13+)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val notifOk = checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) ==
                PackageManager.PERMISSION_GRANTED
            card.addView(Ui.statusLine(this, notifOk, "4. Thông báo (để hiện trạng thái bảo vệ và tin nhắn bố mẹ)"))
            if (!notifOk) {
                card.addView(Ui.secondaryButton(this, "Cấp quyền thông báo") {
                    requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 41)
                })
            }
        }

        // 5. Vị trí (chỉ khi bố mẹ muốn xem)
        val locationOk = LocationHelper.hasLocationPermission(this)
        card.addView(
            Ui.statusLine(
                this, locationOk,
                "5. Vị trí (chỉ cần nếu bố mẹ bật xem vị trí trên máy chủ; mặc định tắt)"
            )
        )
        if (!locationOk) {
            card.addView(Ui.secondaryButton(this, "Cấp quyền vị trí") {
                requestPermissions(
                    arrayOf(
                        Manifest.permission.ACCESS_FINE_LOCATION,
                        Manifest.permission.ACCESS_COARSE_LOCATION
                    ),
                    42
                )
            })
        }

        // 6. Tắt tối ưu pin để không bị hệ thống giết dịch vụ
        val batteryOk = isIgnoringBatteryOptimizations()
        card.addView(Ui.statusLine(this, batteryOk, "6. Không tối ưu pin cho QuangDev Kids (để khóa đúng giờ)"))
        if (!batteryOk) {
            card.addView(Ui.secondaryButton(this, "Tắt tối ưu pin cho ứng dụng này") {
                openSettings(
                    Intent(
                        Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                        Uri.parse("package:$packageName")
                    )
                )
            })
        }

        column.addView(card)
    }

    private fun renderActionsCard() {
        val card = Ui.card(this)
        card.addView(Ui.heading(this, "Dành cho bố mẹ"))
        card.addView(Ui.secondaryButton(this, "Ghép nối lại / đổi máy chủ") {
            startActivity(Intent(this, PairActivity::class.java))
        })
        card.addView(Ui.secondaryButton(this, "Gỡ ứng dụng (cần PIN bố mẹ)") {
            askPinThenUninstall()
        })
        card.addView(
            Ui.body(
                this,
                "Lưu ý chống gỡ: QuangDev Kids dùng quyền Quản trị thiết bị nên " +
                    "bé không gỡ trực tiếp được. Đây chưa phải Device Owner nên " +
                    "không chống gỡ tuyệt đối — người rành kỹ thuật vẫn tắt được " +
                    "quản trị trong Cài đặt. Bố mẹ rành kỹ thuật có thể nâng cấp " +
                    "Device Owner qua adb theo hướng dẫn trong README đi kèm mã nguồn.",
                Ui.TEXT_MUTED
            )
        )
        column.addView(card)
    }

    private fun renderPrivacyCard() {
        val card = Ui.card(this)
        card.addView(Ui.heading(this, "Riêng tư"))
        card.addView(
            Ui.body(
                this,
                "• Không đọc tin nhắn, danh bạ, ảnh hay nội dung trong ứng dụng.\n" +
                    "• Chỉ gửi cho máy chủ của bố mẹ: tên ứng dụng + thời gian dùng, " +
                    "pin, trạng thái mạng (VPN, Private DNS, MAC Wi-Fi, Wi-Fi/4G).\n" +
                    "• Vị trí chỉ gửi khi bố mẹ bật trên máy chủ và đã cấp quyền; " +
                    "khi bật, app hiện rõ \"Bố mẹ đang xem vị trí\".\n" +
                    "• Thông báo thường trực luôn cho biết QuangDev Kids đang chạy.",
                Ui.TEXT_MUTED
            )
        )
        column.addView(card)
    }

    // --------------------------------------------------------------- helpers

    private fun isDeviceAdminActive(): Boolean {
        val dpm = getSystemService(Context.DEVICE_POLICY_SERVICE) as? DevicePolicyManager
            ?: return false
        return dpm.isAdminActive(QdkDeviceAdminReceiver.component(this))
    }

    private fun isIgnoringBatteryOptimizations(): Boolean {
        val pm = getSystemService(Context.POWER_SERVICE) as? PowerManager ?: return false
        return pm.isIgnoringBatteryOptimizations(packageName)
    }

    private fun openSettings(intent: Intent) {
        try {
            startActivity(intent)
        } catch (e: Exception) {
            Toast.makeText(
                this,
                "Không mở được trang Cài đặt này trên thiết bị. Hãy mở Cài đặt thủ công.",
                Toast.LENGTH_LONG
            ).show()
        }
    }

    /** Gỡ đúng cách: nhập PIN bố mẹ -> tắt quản trị thiết bị -> mở trang gỡ. */
    private fun askPinThenUninstall() {
        val hash = Prefs.pinHash(this)
        if (hash.isEmpty()) {
            Toast.makeText(
                this,
                "Chưa đồng bộ được với máy chủ nên chưa kiểm tra PIN được. " +
                    "Hãy đồng bộ trước, hoặc tắt Quản trị thiết bị trong Cài đặt rồi gỡ.",
                Toast.LENGTH_LONG
            ).show()
            return
        }
        val input = EditText(this).apply {
            hint = "PIN bố mẹ"
            inputType = InputType.TYPE_CLASS_NUMBER or InputType.TYPE_NUMBER_VARIATION_PASSWORD
        }
        AlertDialog.Builder(this)
            .setTitle("Gỡ QuangDev Kids")
            .setMessage("Nhập PIN bố mẹ để tắt quản trị thiết bị và gỡ ứng dụng.")
            .setView(input)
            .setPositiveButton("Tiếp tục") { _, _ ->
                val pin = input.text.toString()
                if (!PinHelper.verify(pin, hash)) {
                    Toast.makeText(this, "PIN chưa đúng.", Toast.LENGTH_SHORT).show()
                    return@setPositiveButton
                }
                val dpm = getSystemService(Context.DEVICE_POLICY_SERVICE)
                    as? DevicePolicyManager
                try {
                    dpm?.removeActiveAdmin(QdkDeviceAdminReceiver.component(this))
                } catch (e: Exception) {
                    // Nếu là Device Owner thì không tắt theo cách này được.
                    Toast.makeText(
                        this,
                        "Không tắt được quản trị (có thể đang là Device Owner). " +
                            "Xem hướng dẫn gỡ Device Owner trong README.",
                        Toast.LENGTH_LONG
                    ).show()
                    return@setPositiveButton
                }
                Prefs.clearPairing(this)
                try {
                    startActivity(
                        Intent(Intent.ACTION_DELETE, Uri.parse("package:$packageName"))
                    )
                } catch (e: Exception) {
                    Toast.makeText(
                        this,
                        "Đã tắt quản trị. Hãy gỡ QuangDev Kids trong Cài đặt → Ứng dụng.",
                        Toast.LENGTH_LONG
                    ).show()
                }
            }
            .setNegativeButton("Hủy", null)
            .show()
    }

    override fun onRequestPermissionsResult(
        requestCode: Int,
        permissions: Array<out String>,
        grantResults: IntArray
    ) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (::column.isInitialized) render()
        if (requestCode == 42 && LocationHelper.hasLocationPermission(this)) {
            AgentService.syncNow(this)
        }
    }
}
