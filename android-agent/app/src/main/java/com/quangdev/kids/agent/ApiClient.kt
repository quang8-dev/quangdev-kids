package com.quangdev.kids.agent

import org.json.JSONArray
import org.json.JSONObject
import java.io.BufferedReader
import java.io.InputStreamReader
import java.net.HttpURLConnection
import java.net.URL

/** Luật từng ứng dụng do máy chủ gửi xuống. mode: "gioi-han" | "cam" | "trang". */
data class AppRule(
    val packageName: String,
    val name: String,
    val mode: String,
    val limitMin: Int,
    val usedMin: Int,
    val blocked: Boolean
)

/** Lệnh bố mẹ gửi từ máy chủ. action: "lock" | "unlock" | "message". */
data class AgentCommand(val action: String, val note: String)

data class PairResult(
    val agentId: String,
    val token: String,
    val kidId: String,
    val kidName: String
)

data class SyncResult(
    val locked: Boolean,
    val lockReason: String,
    val remainMin: Int,
    val limitMin: Int,
    val usedMin: Int,
    val pinHash: String,
    val locationEnabled: Boolean,
    val appRules: List<AppRule>,
    val commands: List<AgentCommand>,
    val serverTime: String
)

data class UsageEntry(val packageName: String, val name: String, val secToday: Long)

data class LocationFix(val lat: Double, val lng: Double, val acc: Float)

class ApiException(message: String) : Exception(message)

/**
 * Client HTTP nhẹ bằng HttpURLConnection + org.json.
 * Giao thức với máy chủ QuangDev Kids trên laptop (http://<IP>:8795):
 *   POST /api/agent/pair  -> ghép nối bằng mã 6-8 ký tự
 *   POST /api/agent/sync  -> đồng bộ trạng thái, header X-Agent-Token
 * Mọi hàm ở đây phải gọi từ luồng nền (không phải UI thread).
 */
object ApiClient {

    private const val CONNECT_TIMEOUT_MS = 8_000
    private const val READ_TIMEOUT_MS = 12_000

    /** Chuẩn hóa địa chỉ bố mẹ nhập: thêm http:// và cổng 8795 nếu thiếu. */
    fun normalizeServerUrl(raw: String): String {
        var s = raw.trim().trimEnd('/')
        if (s.isEmpty()) return ""
        if (!s.startsWith("http://", ignoreCase = true) &&
            !s.startsWith("https://", ignoreCase = true)
        ) {
            s = "http://$s"
        }
        // Nếu chưa có cổng (sau dấu :// không có ":cổng") thì thêm :8795
        val afterScheme = s.substringAfter("://")
        val hostPart = afterScheme.substringBefore("/")
        if (!hostPart.contains(":")) {
            s = s.replaceFirst(hostPart, "$hostPart:8795")
        }
        return s
    }

    fun pair(
        serverUrl: String,
        code: String,
        name: String,
        platform: String,
        model: String,
        appVersion: String,
        mac: String
    ): PairResult {
        val body = JSONObject()
            .put("code", code.trim().uppercase())
            .put("name", name)
            .put("platform", platform)
            .put("model", model)
            .put("app_version", appVersion)
            .put("mac", mac)
        val resp = postJson("$serverUrl/api/agent/pair", body, token = null)
        val token = resp.optString("token")
        if (token.isEmpty()) throw ApiException("Máy chủ không trả token ghép nối.")
        return PairResult(
            agentId = resp.optString("agent_id"),
            token = token,
            kidId = resp.optString("kid_id"),
            kidName = resp.optString("kid_name")
        )
    }

    fun sync(
        serverUrl: String,
        token: String,
        battery: Int,
        vpn: Boolean,
        dns: String,
        mac: String,
        networkType: String,
        foregroundPackage: String,
        usage: List<UsageEntry>,
        location: LocationFix?
    ): SyncResult {
        val usageArr = JSONArray()
        for (u in usage) {
            usageArr.put(
                JSONObject()
                    .put("package", u.packageName)
                    .put("name", u.name)
                    .put("sec_today", u.secToday)
            )
        }
        val body = JSONObject()
            .put("battery", battery)
            .put("vpn", vpn)
            .put("dns", dns)
            .put("mac", mac)
            .put("network_type", networkType)
            .put("foreground_package", foregroundPackage)
            .put("usage", usageArr)
        if (location != null) {
            body.put(
                "location",
                JSONObject()
                    .put("lat", location.lat)
                    .put("lng", location.lng)
                    .put("acc", location.acc.toDouble())
            )
        } else {
            body.put("location", JSONObject.NULL)
        }

        val resp = postJson("$serverUrl/api/agent/sync", body, token = token)

        val rules = mutableListOf<AppRule>()
        val rulesArr = resp.optJSONArray("app_rules")
        if (rulesArr != null) {
            for (i in 0 until rulesArr.length()) {
                val o = rulesArr.optJSONObject(i) ?: continue
                rules.add(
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
        }

        val commands = mutableListOf<AgentCommand>()
        val cmdArr = resp.optJSONArray("commands")
        if (cmdArr != null) {
            for (i in 0 until cmdArr.length()) {
                val o = cmdArr.optJSONObject(i) ?: continue
                commands.add(
                    AgentCommand(
                        action = o.optString("action"),
                        note = o.optString("note")
                    )
                )
            }
        }

        return SyncResult(
            locked = resp.optBoolean("locked", false),
            lockReason = resp.optString("lock_reason"),
            remainMin = resp.optInt("remain_min", -1),
            limitMin = resp.optInt("limit_min", 0),
            usedMin = resp.optInt("used_min", 0),
            pinHash = resp.optString("pin_hash"),
            locationEnabled = resp.optBoolean("location_enabled", false),
            appRules = rules,
            commands = commands,
            serverTime = resp.optString("server_time")
        )
    }

    private fun postJson(url: String, body: JSONObject, token: String?): JSONObject {
        var conn: HttpURLConnection? = null
        try {
            conn = (URL(url).openConnection() as HttpURLConnection).apply {
                requestMethod = "POST"
                connectTimeout = CONNECT_TIMEOUT_MS
                readTimeout = READ_TIMEOUT_MS
                doOutput = true
                setRequestProperty("Content-Type", "application/json; charset=utf-8")
                setRequestProperty("Accept", "application/json")
                if (!token.isNullOrEmpty()) {
                    setRequestProperty("X-Agent-Token", token)
                }
            }
            val bytes = body.toString().toByteArray(Charsets.UTF_8)
            conn.outputStream.use { it.write(bytes) }

            val status = conn.responseCode
            val stream = if (status in 200..299) conn.inputStream else conn.errorStream
            val text = if (stream != null) {
                BufferedReader(InputStreamReader(stream, Charsets.UTF_8)).use { it.readText() }
            } else {
                ""
            }
            if (status !in 200..299) {
                val serverMsg = try {
                    JSONObject(text).optString("error")
                } catch (e: Exception) {
                    ""
                }
                throw ApiException(
                    when {
                        status == 401 || status == 403 ->
                            "Máy chủ từ chối (mã ghép nối sai/hết hạn hoặc token không còn hiệu lực). Hãy tạo mã mới trên laptop rồi ghép lại."
                        serverMsg.isNotEmpty() -> "Máy chủ báo lỗi: $serverMsg"
                        else -> "Máy chủ trả lỗi HTTP $status."
                    }
                )
            }
            return if (text.isBlank()) JSONObject() else JSONObject(text)
        } catch (e: ApiException) {
            throw e
        } catch (e: Exception) {
            throw ApiException(
                "Không kết nối được máy chủ QuangDev Kids. Kiểm tra laptop đang bật phần mềm, " +
                    "thiết bị cùng mạng Wi-Fi nhà và địa chỉ máy chủ đúng. (${e.message ?: e.javaClass.simpleName})"
            )
        } finally {
            conn?.disconnect()
        }
    }
}
