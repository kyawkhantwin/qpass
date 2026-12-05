package com.shwebank.myapplication

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Best-effort launch for the API 25 kiosk image; validate startup policy on device firmware. */
class KioskBootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED) return
        val launch = Intent(context, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        runCatching { context.startActivity(launch) }
    }
}
