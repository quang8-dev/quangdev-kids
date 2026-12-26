package com.quangdev.kids.agent

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Khởi động lại agent sau khi thiết bị khởi động (nếu đã ghép nối). */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent?) {
        val action = intent?.action ?: return
        if (action == Intent.ACTION_BOOT_COMPLETED ||
            action == "android.intent.action.QUICKBOOT_POWERON"
        ) {
            if (Prefs.isPaired(context)) {
                AgentService.start(context)
            }
        }
    }
}
