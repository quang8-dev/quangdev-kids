package com.quangdev.kids.agent

import android.app.AppOpsManager
import android.app.usage.UsageEvents
import android.app.usage.UsageStatsManager
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.os.Process
import java.util.Calendar

/**
 * Thời gian sử dụng ứng dụng qua UsageStatsManager.
 * Cần bố mẹ cấp quyền "Truy cập dữ liệu sử dụng" (Usage Access) trong Cài đặt.
 * Chỉ lấy tên gói + tên ứng dụng + số giây dùng hôm nay — không đọc nội dung.
 */
object UsageHelper {

    fun hasUsageAccess(context: Context): Boolean {
        val appOps = context.getSystemService(Context.APP_OPS_SERVICE) as? AppOpsManager
            ?: return false
        val mode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            appOps.unsafeCheckOpNoThrow(
                AppOpsManager.OPSTR_GET_USAGE_STATS,
                Process.myUid(),
                context.packageName
            )
        } else {
            @Suppress("DEPRECATION")
            appOps.checkOpNoThrow(
                AppOpsManager.OPSTR_GET_USAGE_STATS,
                Process.myUid(),
                context.packageName
            )
        }
        return mode == AppOpsManager.MODE_ALLOWED
    }

    fun appLabel(context: Context, packageName: String): String {
        return try {
            val pm = context.packageManager
            val info = pm.getApplicationInfo(packageName, 0)
            pm.getApplicationLabel(info).toString()
        } catch (e: PackageManager.NameNotFoundException) {
            packageName
        } catch (e: Exception) {
            packageName
        }
    }

    /** Tổng thời gian dùng hôm nay (từ 0h) theo từng gói, chỉ lấy gói có dùng. */
    fun usageToday(context: Context): List<UsageEntry> {
        if (!hasUsageAccess(context)) return emptyList()
        val usm = context.getSystemService(Context.USAGE_STATS_SERVICE)
            as? UsageStatsManager ?: return emptyList()

        val cal = Calendar.getInstance().apply {
            set(Calendar.HOUR_OF_DAY, 0)
            set(Calendar.MINUTE, 0)
            set(Calendar.SECOND, 0)
            set(Calendar.MILLISECOND, 0)
        }
        val start = cal.timeInMillis
        val end = System.currentTimeMillis()

        val stats = try {
            usm.queryUsageStats(UsageStatsManager.INTERVAL_DAILY, start, end)
        } catch (e: Exception) {
            null
        } ?: return emptyList()

        // queryUsageStats có thể trả nhiều bản ghi cho cùng một gói: cộng dồn.
        val byPackage = LinkedHashMap<String, Long>()
        for (s in stats) {
            if (s.packageName == context.packageName) continue
            val sec = s.totalTimeInForeground / 1000
            if (sec <= 0) continue
            byPackage[s.packageName] = (byPackage[s.packageName] ?: 0L) + sec
        }
        return byPackage.entries
            .sortedByDescending { it.value }
            .take(60)
            .map { (pkg, sec) -> UsageEntry(pkg, appLabel(context, pkg), sec) }
    }

    /**
     * Gói ứng dụng đang ở tiền cảnh, suy ra từ sự kiện UsageEvents gần nhất.
     * Trả về "" nếu chưa có quyền Usage Access hoặc không xác định được.
     */
    fun foregroundPackage(context: Context): String {
        if (!hasUsageAccess(context)) return ""
        val usm = context.getSystemService(Context.USAGE_STATS_SERVICE)
            as? UsageStatsManager ?: return ""

        val end = System.currentTimeMillis()
        val begin = end - 10 * 60_000L // nhìn lại 10 phút
        var lastPackage = ""
        var lastTime = 0L
        try {
            val events = usm.queryEvents(begin, end)
            val event = UsageEvents.Event()
            val resumedType = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                UsageEvents.Event.ACTIVITY_RESUMED
            } else {
                @Suppress("DEPRECATION")
                UsageEvents.Event.MOVE_TO_FOREGROUND
            }
            while (events.hasNextEvent()) {
                events.getNextEvent(event)
                if (event.eventType == resumedType && event.timeStamp >= lastTime) {
                    lastTime = event.timeStamp
                    lastPackage = event.packageName ?: ""
                }
            }
        } catch (e: Exception) {
            // Bỏ qua, dùng cách dự phòng bên dưới.
        }
        if (lastPackage.isNotEmpty()) return lastPackage

        // Dự phòng: gói có lastTimeUsed mới nhất trong giờ qua.
        return try {
            val stats = usm.queryUsageStats(
                UsageStatsManager.INTERVAL_DAILY, end - 3_600_000L, end
            ) ?: return ""
            stats.maxByOrNull { it.lastTimeUsed }?.packageName ?: ""
        } catch (e: Exception) {
            ""
        }
    }
}
