package com.quangdev.kids.agent

import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.wifi.WifiManager
import android.os.BatteryManager
import android.os.Build
import java.net.NetworkInterface
import java.util.Collections

/**
 * Thông tin mạng/pin gửi kèm mỗi lần đồng bộ để bố mẹ phát hiện lách luật:
 * VPN đang bật, Private DNS tự đặt, địa chỉ MAC Wi-Fi, loại mạng.
 * Chỉ đọc trạng thái mạng — không đọc nội dung truy cập.
 */
object NetInfo {

    fun batteryPercent(context: Context): Int {
        return try {
            val intent = context.registerReceiver(
                null, IntentFilter(Intent.ACTION_BATTERY_CHANGED)
            )
            val level = intent?.getIntExtra(BatteryManager.EXTRA_LEVEL, -1) ?: -1
            val scale = intent?.getIntExtra(BatteryManager.EXTRA_SCALE, -1) ?: -1
            if (level >= 0 && scale > 0) level * 100 / scale else -1
        } catch (e: Exception) {
            -1
        }
    }

    private fun activeCapabilities(context: Context): NetworkCapabilities? {
        val cm = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
            ?: return null
        val network = cm.activeNetwork ?: return null
        return cm.getNetworkCapabilities(network)
    }

    /** "wifi" | "cellular" | "ethernet" | "none" */
    fun networkType(context: Context): String {
        val caps = activeCapabilities(context) ?: return "none"
        return when {
            caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> "wifi"
            caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> "cellular"
            caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> "ethernet"
            else -> "none"
        }
    }

    /** VPN đang bật là dấu hiệu có thể lách lọc nội dung. */
    fun isVpnActive(context: Context): Boolean {
        val caps = activeCapabilities(context) ?: return false
        return caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
    }

    /**
     * Tên máy chủ Private DNS (DNS riêng tư) nếu bé tự đặt, ví dụ
     * "dns.google". Rỗng nếu dùng DNS tự động của mạng.
     */
    fun privateDnsHostname(context: Context): String {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.P) return ""
        return try {
            val cm = context.getSystemService(Context.CONNECTIVITY_SERVICE)
                as? ConnectivityManager ?: return ""
            val network = cm.activeNetwork ?: return ""
            val props = cm.getLinkProperties(network) ?: return ""
            props.privateDnsServerName ?: ""
        } catch (e: Exception) {
            ""
        }
    }

    /**
     * Địa chỉ MAC Wi-Fi. Android đời mới thường trả 02:00:00:00:00:00 cho ứng
     * dụng thường và dùng MAC ngẫu nhiên theo từng mạng — khi đó máy chủ nên
     * nhận diện thiết bị qua token ghép nối, MAC chỉ để tham khảo/cắt mạng
     * trên modem nếu khớp.
     */
    @Suppress("DEPRECATION")
    fun wifiMac(context: Context): String {
        // Cách 1: đọc trực tiếp từ giao diện wlan0 (một số máy còn cho phép).
        try {
            val interfaces = Collections.list(NetworkInterface.getNetworkInterfaces())
            for (nif in interfaces) {
                if (!nif.name.equals("wlan0", ignoreCase = true)) continue
                val addr = nif.hardwareAddress ?: continue
                if (addr.isEmpty()) continue
                val mac = addr.joinToString(":") { String.format("%02X", it.toInt() and 0xff) }
                if (mac != "02:00:00:00:00:00") return mac
            }
        } catch (e: Exception) {
            // Bỏ qua, thử cách 2.
        }
        // Cách 2: WifiManager (thường bị Android che thành 02:00:...).
        return try {
            val wm = context.applicationContext
                .getSystemService(Context.WIFI_SERVICE) as? WifiManager
            wm?.connectionInfo?.macAddress ?: ""
        } catch (e: Exception) {
            ""
        }
    }
}
