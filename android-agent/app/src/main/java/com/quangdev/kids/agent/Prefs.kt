package com.quangdev.kids.agent

import android.content.Context
import android.content.SharedPreferences
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey
import org.json.JSONArray
import org.json.JSONObject

/**
 * Lưu trạng thái agent.
 *
 * Token ghép nối (và toàn bộ trạng thái) nằm trong EncryptedSharedPreferences
 * (AES-256, khóa trong Android Keystore). Nếu thiết bị lỗi Keystore hiếm gặp,
 * dự phòng về SharedPreferences thường để app vẫn chạy được — khi đó bố mẹ nên
 * ghép nối lại trên thiết bị khác / đặt lại máy.
 */
object Prefs {

    private const val FILE_NAME = "qdk_secure_prefs"

    @Volatile
    private var cached: SharedPreferences? = null

    fun get(context: Context): SharedPreferences {
        cached?.let { return it }
        synchronized(this) {
            cached?.let { return it }
            val app = context.applicationContext
            val prefs: SharedPreferences = try {
                val masterKey = MasterKey.Builder(app)
                    .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
                    .build()
                EncryptedSharedPreferences.create(
                    app,
                    FILE_NAME,
                    masterKey,
                    EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
                    EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM
                )
            } catch (e: Exception) {
                // Keystore hỏng (hiếm): vẫn cho app hoạt động.
                app.getSharedPreferences(FILE_NAME + "_fallback", Context.MODE_PRIVATE)
            }
            cached = prefs
            return prefs
        }
    }

    // ---- Ghép nối ----
    fun serverUrl(context: Context): String = get(context).getString("server_url", "") ?: ""
    fun agentId(context: Context): String = get(context).getString("agent_id", "") ?: ""
    fun token(context: Context): String = get(context).getString("token", "") ?: ""
    fun kidId(context: Context): String = get(context).getString("kid_id", "") ?: ""
    fun kidName(context: Context): String = get(context).getString("kid_name", "") ?: ""
    fun deviceName(context: Context): String = get(context).getString("device_name", "") ?: ""
    fun isPaired(context: Context): Boolean =
        serverUrl(context).isNotEmpty() && token(context).isNotEmpty()

    fun savePairing(
        context: Context,
        serverUrl: String,
        agentId: String,
        token: String,
        kidId: String,
        kidName: String,
        deviceName: String
    ) {
        get(context).edit()
            .putString("server_url", serverUrl)
            .putString("agent_id", agentId)
            .putString("token", token)
            .putString("kid_id", kidId)
            .putString("kid_name", kidName)
            .putString("device_name", deviceName)
            .apply()
    }

    fun clearPairing(context: Context) {
        get(context).edit().clear().apply()
    }

    // ---- Trạng thái từ lần đồng bộ gần nhất ----
    fun pinHash(context: Context): String = get(context).getString("pin_hash", "") ?: ""
    fun serverLocked(context: Context): Boolean = get(context).getBoolean("locked", false)
    fun lockReason(context: Context): String = get(context).getString("lock_reason", "") ?: ""
    fun remainMin(context: Context): Int = get(context).getInt("remain_min", -1)
    fun limitMin(context: Context): Int = get(context).getInt("limit_min", 0)
    fun usedMin(context: Context): Int = get(context).getInt("used_min", 0)
    fun locationEnabled(context: Context): Boolean =
        get(context).getBoolean("location_enabled", false)
    fun lastSyncAt(context: Context): Long = get(context).getLong("last_sync_at", 0L)
    fun lastSyncError(context: Context): String =
        get(context).getString("last_sync_error", "") ?: ""
    fun lastMessage(context: Context): String = get(context).getString("last_message", "") ?: ""

    /** Khóa thủ công bằng lệnh "lock" từ bố mẹ (tắt bằng lệnh "unlock" hoặc PIN). */
    fun manualLocked(context: Context): Boolean = get(context).getBoolean("manual_locked", false)

    fun saveSyncResult(context: Context, r: SyncResult) {
        val rulesJson = JSONArray()
        for (rule in r.appRules) {
            rulesJson.put(
                JSONObject()
                    .put("package", rule.packageName)
                    .put("name", rule.name)
                    .put("mode", rule.mode)
                    .put("limit_min", rule.limitMin)
                    .put("used_min", rule.usedMin)
                    .put("blocked", rule.blocked)
            )
        }
        get(context).edit()
            .putBoolean("locked", r.locked)
            .putString("lock_reason", r.lockReason)
            .putInt("remain_min", r.remainMin)
            .putInt("limit_min", r.limitMin)
            .putInt("used_min", r.usedMin)
            .putString("pin_hash", r.pinHash)
            .putBoolean("location_enabled", r.locationEnabled)
            .putString("app_rules", rulesJson.toString())
            .putLong("last_sync_at", System.currentTimeMillis())
            .putString("last_sync_error", "")
            .apply()
    }

    fun saveSyncError(context: Context, message: String) {
        get(context).edit().putString("last_sync_error", message).apply()
    }

    fun setManualLocked(context: Context, locked: Boolean) {
        get(context).edit().putBoolean("manual_locked", locked).apply()
    }

    fun setLastMessage(context: Context, message: String) {
        get(context).edit().putString("last_message", message).apply()
    }

    fun appRules(context: Context): List<AppRule> {
        val raw = get(context).getString("app_rules", "[]") ?: "[]"
        val out = mutableListOf<AppRule>()
        try {
            val arr = JSONArray(raw)
            for (i in 0 until arr.length()) {
                val o = arr.optJSONObject(i) ?: continue
                out.add(
                    AppRule(
                        packageName = o.optString("package"),
                        name = o.optString("name"),
                        mode = o.optString("mode", "gioi-han"),
                        limitMin = o.optInt("limit_min", 0),
                        usedMin = o.optInt("used_min", 0),
                        blocked = o.optBoolean("blocked", false)
                    )
                )
            }
        } catch (e: Exception) {
            // Dữ liệu hỏng -> coi như chưa có luật; lần đồng bộ sau sẽ ghi lại.
        }
        return out
    }

    // ---- Mở khóa tạm bằng PIN bố mẹ ----
    // tempUnlockPackage rỗng = mở toàn thiết bị; có giá trị = chỉ mở ứng dụng đó.
    fun tempUnlockUntil(context: Context): Long = get(context).getLong("temp_unlock_until", 0L)
    fun tempUnlockPackage(context: Context): String =
        get(context).getString("temp_unlock_package", "") ?: ""

    fun grantTempUnlock(context: Context, packageName: String, minutes: Int) {
        get(context).edit()
            .putLong("temp_unlock_until", System.currentTimeMillis() + minutes * 60_000L)
            .putString("temp_unlock_package", packageName)
            .apply()
    }

    fun isTempUnlocked(context: Context, packageName: String): Boolean {
        if (System.currentTimeMillis() >= tempUnlockUntil(context)) return false
        val scope = tempUnlockPackage(context)
        return scope.isEmpty() || scope == packageName
    }

    /** Ứng dụng đang bị khóa đích danh (để màn hình khóa biết khi nào tự tắt). */
    fun lockTargetPackage(context: Context): String =
        get(context).getString("lock_target_package", "") ?: ""

    fun setLockTargetPackage(context: Context, packageName: String) {
        get(context).edit().putString("lock_target_package", packageName).apply()
    }
}
