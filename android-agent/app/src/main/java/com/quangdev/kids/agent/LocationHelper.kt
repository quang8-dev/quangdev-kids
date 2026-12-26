package com.quangdev.kids.agent

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.os.Bundle
import android.os.Looper
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

/**
 * Vị trí thiết bị — CHỈ lấy khi máy chủ bật location_enabled VÀ bố mẹ đã cấp
 * quyền vị trí. Mặc định tắt. Khi bật, app hiện rõ "Bố mẹ đang xem vị trí".
 * Dùng LocationManager của hệ thống, không cần Google Play services.
 */
object LocationHelper {

    fun hasLocationPermission(context: Context): Boolean {
        val fine = context.checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION)
        val coarse = context.checkSelfPermission(Manifest.permission.ACCESS_COARSE_LOCATION)
        return fine == PackageManager.PERMISSION_GRANTED ||
            coarse == PackageManager.PERMISSION_GRANTED
    }

    /**
     * Lấy một điểm vị trí, chờ tối đa [timeoutMs]. Phải gọi từ luồng nền.
     * Ưu tiên vị trí gần nhất còn mới (< 5 phút), không có mới xin GPS/mạng.
     */
    fun currentLocation(context: Context, timeoutMs: Long = 8_000): LocationFix? {
        if (!hasLocationPermission(context)) return null
        val lm = context.getSystemService(Context.LOCATION_SERVICE) as? LocationManager
            ?: return null

        val providers = listOf(
            LocationManager.GPS_PROVIDER,
            LocationManager.NETWORK_PROVIDER,
            LocationManager.PASSIVE_PROVIDER
        ).filter { provider ->
            try {
                lm.isProviderEnabled(provider)
            } catch (e: Exception) {
                false
            }
        }
        if (providers.isEmpty()) return null

        // Vị trí gần nhất còn đủ mới thì dùng luôn, đỡ tốn pin.
        var best: Location? = null
        for (provider in providers) {
            try {
                val loc = lm.getLastKnownLocation(provider) ?: continue
                if (best == null || loc.time > (best?.time ?: 0L)) best = loc
            } catch (e: SecurityException) {
                return null
            } catch (e: Exception) {
                // Bỏ qua provider lỗi.
            }
        }
        val fresh = best
        if (fresh != null && System.currentTimeMillis() - fresh.time < 5 * 60_000L) {
            return LocationFix(fresh.latitude, fresh.longitude, fresh.accuracy)
        }

        // Xin một lần cập nhật mới.
        val latch = CountDownLatch(1)
        var result: Location? = null
        val listener = object : LocationListener {
            override fun onLocationChanged(location: Location) {
                result = location
                latch.countDown()
            }

            override fun onProviderEnabled(provider: String) {}
            override fun onProviderDisabled(provider: String) {}

            @Deprecated("Deprecated in Java")
            override fun onStatusChanged(provider: String?, status: Int, extras: Bundle?) {}
        }
        return try {
            for (provider in providers) {
                if (provider == LocationManager.PASSIVE_PROVIDER) continue
                try {
                    lm.requestLocationUpdates(provider, 0L, 0f, listener, Looper.getMainLooper())
                } catch (e: Exception) {
                    // Provider không dùng được, thử provider khác.
                }
            }
            latch.await(timeoutMs, TimeUnit.MILLISECONDS)
            val loc = result ?: best
            if (loc != null) LocationFix(loc.latitude, loc.longitude, loc.accuracy) else null
        } catch (e: SecurityException) {
            null
        } catch (e: Exception) {
            val loc = best
            if (loc != null) LocationFix(loc.latitude, loc.longitude, loc.accuracy) else null
        } finally {
            try {
                lm.removeUpdates(listener)
            } catch (e: Exception) {
                // Không sao.
            }
        }
    }
}
