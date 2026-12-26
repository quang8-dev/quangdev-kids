package com.quangdev.kids.agent

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.os.IBinder
import android.provider.Settings
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Dịch vụ nền (foreground service) của QuangDev Kids:
 *  - Thông báo thường trực "QuangDev Kids đang bảo vệ thiết bị này"
 *    để bé và bố mẹ luôn biết agent đang chạy (không chạy lén).
 *  - Đồng bộ với máy chủ mỗi 60 giây và ngay khi bé đổi ứng dụng tiền cảnh.
 *  - Kiểm tra ứng dụng tiền cảnh mỗi 2 giây, mở màn hình khóa khi hết giờ /
 *    tới giờ ngủ / ứng dụng bị cấm hoặc hết hạn mức riêng.
 */
class AgentService : Service() {

    private var scheduler: ScheduledExecutorService? = null
    private var workerThread: HandlerThread? = null
    private var worker: Handler? = null

    private val syncing = AtomicBoolean(false)
    @Volatile private var lastForeground = ""
    @Volatile private var lastSyncAtMs = 0L
    @Volatile private var lastLockShownAtMs = 0L
    @Volatile private var lastLockPackage = ""

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        createChannels()
        startForegroundWithNotification()
        workerThread = HandlerThread("qdk-agent").apply { start() }
        worker = Handler(workerThread!!.looper)

        val exec = Executors.newSingleThreadScheduledExecutor()
        scheduler = exec
        // Đồng bộ định kỳ mỗi 60 giây (lần đầu sau 2 giây).
        exec.scheduleWithFixedDelay({ requestSync(force = true) }, 2, 60, TimeUnit.SECONDS)
        // Kiểm tra ứng dụng tiền cảnh mỗi 2 giây để khóa kịp thời.
        exec.scheduleWithFixedDelay({ checkForeground() }, 3, 2, TimeUnit.SECONDS)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_SYNC_NOW) {
            requestSync(force = true)
        }
        // Nếu hệ thống giết dịch vụ, hãy khởi động lại khi có thể.
        return START_STICKY
    }

    override fun onDestroy() {
        scheduler?.shutdownNow()
        workerThread?.quitSafely()
        super.onDestroy()
    }

    // ------------------------------------------------------------------ sync

    private fun requestSync(force: Boolean) {
        if (!Prefs.isPaired(this)) return
        val now = System.currentTimeMillis()
        if (!force && now - lastSyncAtMs < 5_000) return // chống đồng bộ dồn dập
        if (!syncing.compareAndSet(false, true)) return
        worker?.post {
            try {
                doSync()
            } finally {
                syncing.set(false)
            }
        }
    }

    private fun doSync() {
        val context = applicationContext
        val foreground = UsageHelper.foregroundPackage(context)
        if (foreground.isNotEmpty()) lastForeground = foreground

        // Vị trí: chỉ lấy khi bố mẹ bật trên máy chủ (lần đồng bộ trước)
        // VÀ đã cấp quyền. Mặc định tắt.
        val location = if (Prefs.locationEnabled(context) &&
            LocationHelper.hasLocationPermission(context)
        ) {
            LocationHelper.currentLocation(context)
        } else {
            null
        }

        try {
            val wasLocationEnabled = Prefs.locationEnabled(context)
            val result = ApiClient.sync(
                serverUrl = Prefs.serverUrl(context),
                token = Prefs.token(context),
                battery = NetInfo.batteryPercent(context),
                vpn = NetInfo.isVpnActive(context),
                dns = NetInfo.privateDnsHostname(context),
                mac = NetInfo.wifiMac(context),
                networkType = NetInfo.networkType(context),
                foregroundPackage = foreground,
                usage = UsageHelper.usageToday(context),
                location = location
            )
            lastSyncAtMs = System.currentTimeMillis()
            Prefs.saveSyncResult(context, result)
            handleCommands(result.commands)
            updateNotification()
            enforceLock(foreground)
            // Bố mẹ vừa bật xem vị trí: đồng bộ lại sớm để gửi điểm đầu tiên.
            if (!wasLocationEnabled && result.locationEnabled) {
                scheduler?.schedule(Runnable { requestSync(force = true) }, 5, TimeUnit.SECONDS)
            }
        } catch (e: Exception) {
            Prefs.saveSyncError(context, e.message ?: "Không đồng bộ được.")
            updateNotification()
            // Mất mạng vẫn giữ nguyên trạng thái khóa gần nhất (khóa offline).
            enforceLock(foreground)
        }
    }

    private fun handleCommands(commands: List<AgentCommand>) {
        for (cmd in commands) {
            when (cmd.action) {
                "lock" -> {
                    Prefs.setManualLocked(this, true)
                    if (cmd.note.isNotEmpty()) Prefs.setLastMessage(this, cmd.note)
                }
                "unlock" -> {
                    Prefs.setManualLocked(this, false)
                    // Mở tạm 15 phút để không bị khóa lại ngay bởi lịch cũ.
                    Prefs.grantTempUnlock(this, "", TEMP_UNLOCK_MINUTES)
                }
                "message" -> {
                    if (cmd.note.isNotEmpty()) {
                        Prefs.setLastMessage(this, cmd.note)
                        showMessageNotification(cmd.note)
                    }
                }
            }
        }
    }

    // ------------------------------------------------------------ enforcement

    private fun checkForeground() {
        if (!Prefs.isPaired(this)) return
        val foreground = UsageHelper.foregroundPackage(this)
        if (foreground.isEmpty()) return
        if (foreground != lastForeground) {
            lastForeground = foreground
            // Đổi ứng dụng tiền cảnh -> đồng bộ ngay (có chống dồn dập 5 giây).
            requestSync(force = false)
        }
        enforceLock(foreground)
    }

    /**
     * Quyết định có mở màn hình khóa hay không cho ứng dụng tiền cảnh.
     * Không khóa: ứng dụng của chính QuangDev Kids, giao diện hệ thống,
     * điện thoại khẩn cấp, ứng dụng danh sách trắng (mode "trang").
     * Cài đặt hệ thống chỉ mở sau khi nhập PIN (nút trong màn hình khóa).
     */
    private fun enforceLock(foreground: String) {
        if (foreground.isEmpty()) return
        if (foreground == packageName) return
        if (foreground in ESSENTIAL_PACKAGES) return

        val rule = Prefs.appRules(this).firstOrNull { it.packageName == foreground }
        if (rule?.mode == "trang") return // danh sách trắng: luôn được dùng
        if (Prefs.isTempUnlocked(this, foreground)) return

        val globalLocked = Prefs.serverLocked(this) || Prefs.manualLocked(this)
        val appBlocked = rule != null && (rule.blocked || rule.mode == "cam")
        if (!globalLocked && !appBlocked) return

        val now = System.currentTimeMillis()
        if (foreground == lastLockPackage && now - lastLockShownAtMs < 3_000) return
        lastLockPackage = foreground
        lastLockShownAtMs = now

        val reason = when {
            appBlocked && !globalLocked -> {
                val name = rule?.name?.ifEmpty { UsageHelper.appLabel(this, foreground) }
                    ?: UsageHelper.appLabel(this, foreground)
                if (rule?.mode == "cam") {
                    "Ứng dụng \"$name\" đang bị bố mẹ cấm trên thiết bị này."
                } else {
                    "Ứng dụng \"$name\" đã hết thời gian được dùng hôm nay."
                }
            }
            Prefs.manualLocked(this) && Prefs.lastMessage(this).isNotEmpty() ->
                Prefs.lastMessage(this)
            Prefs.lockReason(this).isNotEmpty() -> Prefs.lockReason(this)
            else -> "Đã hết thời gian chơi hoặc tới giờ nghỉ. Bố mẹ nhập PIN để mở khóa."
        }
        showLockScreen(foreground, reason, appBlocked && !globalLocked)
    }

    private fun showLockScreen(targetPackage: String, reason: String, appOnly: Boolean) {
        Prefs.setLockTargetPackage(this, if (appOnly) targetPackage else "")
        val intent = Intent(this, LockActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or
                Intent.FLAG_ACTIVITY_CLEAR_TOP or
                Intent.FLAG_ACTIVITY_SINGLE_TOP
            putExtra(LockActivity.EXTRA_REASON, reason)
            putExtra(LockActivity.EXTRA_TARGET_PACKAGE, if (appOnly) targetPackage else "")
        }
        if (Settings.canDrawOverlays(this)) {
            // Có quyền "Hiển thị trên ứng dụng khác": mở thẳng màn hình khóa.
            try {
                startActivity(intent)
                return
            } catch (e: Exception) {
                // Rơi xuống thông báo toàn màn hình bên dưới.
            }
        }
        // Chưa có quyền overlay: dùng thông báo toàn màn hình (full-screen intent).
        val pending = PendingIntent.getActivity(
            this, 2001, intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        val notification = Notification.Builder(this, CHANNEL_LOCK)
            .setSmallIcon(android.R.drawable.ic_lock_lock)
            .setContentTitle("QuangDev Kids đã khóa thiết bị")
            .setContentText(reason)
            .setCategory(Notification.CATEGORY_ALARM)
            .setPriority(Notification.PRIORITY_MAX)
            .setFullScreenIntent(pending, true)
            .setContentIntent(pending)
            .setAutoCancel(true)
            .build()
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        nm.notify(NOTIF_LOCK_ID, notification)
    }

    // ------------------------------------------------------------- notification

    private fun createChannels() {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        nm.createNotificationChannel(
            NotificationChannel(
                CHANNEL_SERVICE,
                "QuangDev Kids đang bảo vệ",
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "Thông báo thường trực cho biết QuangDev Kids đang chạy."
                setShowBadge(false)
            }
        )
        nm.createNotificationChannel(
            NotificationChannel(
                CHANNEL_LOCK,
                "Khóa thiết bị và tin nhắn bố mẹ",
                NotificationManager.IMPORTANCE_HIGH
            ).apply {
                description = "Màn hình khóa và tin nhắn bố mẹ gửi tới thiết bị."
            }
        )
    }

    private fun buildServiceNotification(): Notification {
        val openApp = PendingIntent.getActivity(
            this, 1001,
            Intent(this, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
            },
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        val detail = StringBuilder()
        val kid = Prefs.kidName(this)
        if (kid.isNotEmpty()) detail.append("Bé: $kid")
        val remain = Prefs.remainMin(this)
        if (Prefs.serverLocked(this) || Prefs.manualLocked(this)) {
            if (detail.isNotEmpty()) detail.append(" • ")
            detail.append("Đang khóa")
        } else if (remain >= 0) {
            if (detail.isNotEmpty()) detail.append(" • ")
            detail.append("Còn $remain phút chơi hôm nay")
        }
        if (Prefs.locationEnabled(this)) {
            if (detail.isNotEmpty()) detail.append(" • ")
            detail.append("Bố mẹ đang xem vị trí")
        }
        if (detail.isEmpty()) detail.append("Chạm để xem trạng thái và quyền đã cấp")

        return Notification.Builder(this, CHANNEL_SERVICE)
            .setSmallIcon(android.R.drawable.ic_lock_lock)
            .setContentTitle(getString(R.string.service_notification_title))
            .setContentText(detail.toString())
            .setContentIntent(openApp)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .build()
    }

    private fun startForegroundWithNotification() {
        val notification = buildServiceNotification()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(
                NOTIF_SERVICE_ID, notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
            )
        } else {
            startForeground(NOTIF_SERVICE_ID, notification)
        }
    }

    private fun updateNotification() {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        nm.notify(NOTIF_SERVICE_ID, buildServiceNotification())
    }

    private fun showMessageNotification(message: String) {
        val openApp = PendingIntent.getActivity(
            this, 1002,
            Intent(this, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
            },
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        val notification = Notification.Builder(this, CHANNEL_LOCK)
            .setSmallIcon(android.R.drawable.ic_dialog_email)
            .setContentTitle("Tin nhắn từ bố mẹ")
            .setContentText(message)
            .setStyle(Notification.BigTextStyle().bigText(message))
            .setContentIntent(openApp)
            .setAutoCancel(true)
            .build()
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        nm.notify(NOTIF_MESSAGE_ID, notification)
    }

    companion object {
        const val ACTION_SYNC_NOW = "com.quangdev.kids.agent.SYNC_NOW"
        const val TEMP_UNLOCK_MINUTES = 15

        private const val CHANNEL_SERVICE = "qdk_service"
        private const val CHANNEL_LOCK = "qdk_lock"
        private const val NOTIF_SERVICE_ID = 8795
        private const val NOTIF_LOCK_ID = 8796
        private const val NOTIF_MESSAGE_ID = 8797

        /** Ứng dụng thiết yếu không bao giờ khóa (gọi khẩn cấp, giao diện hệ thống). */
        private val ESSENTIAL_PACKAGES = setOf(
            "com.android.systemui",
            "com.android.dialer",
            "com.google.android.dialer",
            "com.android.emergency",
            "com.android.phone",
            "com.android.server.telecom"
        )

        fun start(context: Context) {
            val intent = Intent(context, AgentService::class.java)
            try {
                context.startForegroundService(intent)
            } catch (e: Exception) {
                // Android 12+ hạn chế khởi động foreground service từ nền trong
                // một số trường hợp; lần mở app / khởi động máy sau sẽ chạy lại.
            }
        }

        fun syncNow(context: Context) {
            val intent = Intent(context, AgentService::class.java).apply {
                action = ACTION_SYNC_NOW
            }
            try {
                context.startForegroundService(intent)
            } catch (e: Exception) {
                start(context)
            }
        }
    }
}
