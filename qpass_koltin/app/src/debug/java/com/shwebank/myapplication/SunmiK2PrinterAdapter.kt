package com.shwebank.myapplication

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Typeface
import android.text.Layout
import android.text.StaticLayout
import android.text.TextPaint
import com.sunmi.peripheral.printer.InnerPrinterCallback
import com.sunmi.peripheral.printer.InnerPrinterManager
import com.sunmi.peripheral.printer.SunmiPrinterService

internal class SunmiK2PrinterAdapter(private val context: Context) {
    @Volatile private var service: SunmiPrinterService? = null
    private var callback: InnerPrinterCallback? = null
    val connected: Boolean get() = service != null

    fun connect(onConnection: (Boolean) -> Unit) {
        val listener = object : InnerPrinterCallback() {
            override fun onConnected(printer: SunmiPrinterService?) {
                if (callback !== this) return
                service = printer
                onConnection(printer != null)
            }

            override fun onDisconnected() {
                if (callback !== this) return
                service = null
                onConnection(false)
            }
        }
        callback = listener
        val bound = runCatching { InnerPrinterManager.getInstance().bindService(context, listener) }.getOrDefault(false)
        if (!bound) {
            callback = null
            onConnection(false)
        }
    }

    fun submitDiagnostic(): Boolean {
        val printer = service ?: return false
        return runCatching {
            if (printer.updatePrinterState() != 1) return false
            val slip = renderDiagnostic()
            try {
                printer.printBitmap(slip, null)
                printer.lineWrap(3, null)
                printer.cutPaper(null)
            } finally {
                slip.recycle()
            }
            true
        }.getOrDefault(false)
    }

    fun disconnect() {
        val listener = callback
        callback = null
        service = null
        if (listener != null) runCatching { InnerPrinterManager.getInstance().unBindService(context, listener) }
    }

    private fun renderDiagnostic(): Bitmap {
        val width = 384
        val lines = listOf("QPass · Printer test" to 24f, "TEST 025" to 56f, "တန်းစီလက်မှတ် စမ်းသပ်မှု" to 24f)
        val layouts = lines.map { (text, size) ->
            val paint = TextPaint(TextPaint.ANTI_ALIAS_FLAG).apply {
                color = Color.BLACK
                textSize = size
                typeface = Typeface.DEFAULT_BOLD
            }
            StaticLayout.Builder.obtain(text, 0, text.length, paint, width - 32)
                .setAlignment(Layout.Alignment.ALIGN_CENTER)
                .build()
        }
        val bitmap = Bitmap.createBitmap(width, 32 + layouts.sumOf { it.height + 12 }, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        canvas.drawColor(Color.WHITE)
        canvas.translate(16f, 16f)
        for (layout in layouts) {
            layout.draw(canvas)
            canvas.translate(0f, (layout.height + 12).toFloat())
        }
        return bitmap
    }
}
