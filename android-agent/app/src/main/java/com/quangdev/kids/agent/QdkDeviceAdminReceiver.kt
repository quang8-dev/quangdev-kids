package com.quangdev.kids.agent

import android.app.admin.DeviceAdminReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent

/**
 * Quản trị thiết bị (Device Admin) — chống gỡ ứng dụng khi chưa nhập PIN bố mẹ.
 *
 * LƯU Ý: đây không phải Device Owner nên không chống gỡ tuyệt đối: người rành
 * kỹ thuật vẫn có thể tắt quản trị trong Cài đặt rồi gỡ. Muốn khóa cứng hơn,
 * bố mẹ rành kỹ thuật nâng cấp Device Owner qua adb (xem README). Muốn gỡ đúng
 * cách: mở app -> "Gỡ ứng dụng (cần PIN bố mẹ)".
 */
class QdkDeviceAdminReceiver : DeviceAdminReceiver() {

    override fun onEnabled(context: Context, intent: Intent) {
        super.onEnabled(context, intent)
        AgentService.start(context)
    }

    override fun onDisabled(context: Context, intent: Intent) {
        super.onDisabled(context, intent)
    }

    override fun onDisableRequested(context: Context, intent: Intent): CharSequence {
        return "Tắt quản trị sẽ làm QuangDev Kids không còn khóa được thiết bị " +
            "và có thể bị gỡ. Chỉ bố mẹ mới nên tắt, sau khi nhập PIN trong ứng dụng."
    }

    companion object {
        fun component(context: Context): ComponentName =
            ComponentName(context, QdkDeviceAdminReceiver::class.java)
    }
}
