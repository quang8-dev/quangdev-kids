package com.quangdev.kids.agent

import java.security.MessageDigest

/**
 * PIN bố mẹ mở khóa offline.
 * Máy chủ gửi pin_hash = hex(sha256("quangdev-kids:" + PIN)).
 * Agent băm PIN nhập vào và so khớp — không lưu PIN gốc trên thiết bị.
 */
object PinHelper {

    fun hashPin(pin: String): String {
        val digest = MessageDigest.getInstance("SHA-256")
            .digest(("quangdev-kids:" + pin).toByteArray(Charsets.UTF_8))
        val sb = StringBuilder(digest.size * 2)
        for (b in digest) {
            sb.append(String.format("%02x", b.toInt() and 0xff))
        }
        return sb.toString()
    }

    /** So khớp hằng thời gian để tránh lộ thông tin qua thời gian xử lý. */
    fun verify(pin: String, expectedHashHex: String): Boolean {
        if (pin.isEmpty() || expectedHashHex.isEmpty()) return false
        val actual = hashPin(pin).toByteArray(Charsets.UTF_8)
        val expected = expectedHashHex.lowercase().toByteArray(Charsets.UTF_8)
        return MessageDigest.isEqual(actual, expected)
    }
}
