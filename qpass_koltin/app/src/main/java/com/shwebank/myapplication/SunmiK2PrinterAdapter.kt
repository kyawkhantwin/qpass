package com.shwebank.myapplication

import android.content.Context
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ColorMatrix
import android.graphics.ColorMatrixColorFilter
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.Typeface
import android.text.Layout
import android.text.StaticLayout
import android.text.TextPaint
import androidx.core.content.res.ResourcesCompat
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import com.sunmi.peripheral.printer.InnerPrinterCallback
import com.sunmi.peripheral.printer.InnerResultCallback
import com.sunmi.peripheral.printer.InnerPrinterManager
import com.sunmi.peripheral.printer.SunmiPrinterService
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.withTimeoutOrNull

internal enum class ReceiptPaperProfile(val widthMm: Int, val printableWidthDots: Int) {
    MM58(58, 384),
    MM80(80, 576),
}

/** SUNMI inner-printer bridge. SDK success means commands were submitted, not paper was collected. */
internal class SunmiK2PrinterAdapter(private val context: Context) {
    @Volatile private var service: SunmiPrinterService? = null
    @Volatile private var callback: InnerPrinterCallback? = null
    val connected: Boolean get() = service != null

    fun connect(onConnection: (Boolean) -> Unit = {}) {
        if (callback != null) return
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
        val bound = runCatching {
            InnerPrinterManager.getInstance().bindService(context, listener)
        }.getOrDefault(false)
        if (!bound) {
            callback = null
            service = null
            onConnection(false)
        }
    }

    fun isReady(): Boolean = runCatching { service?.updatePrinterState() == 1 }.getOrDefault(false)

    suspend fun submit(bitmap: Bitmap): Boolean {
        val printer = service ?: return false
        if (!isReady()) return false
        val result = CompletableDeferred<Boolean>()
        val callback = object : InnerResultCallback() {
            override fun onRunResult(success: Boolean) {
                if (!success) result.complete(false)
            }
            override fun onReturnString(value: String?) = Unit
            override fun onRaiseException(code: Int, message: String?) {
                result.complete(false)
            }
            override fun onPrintResult(code: Int, message: String?) {
                result.complete(code == 0)
            }
        }
        try {
            printer.enterPrinterBuffer(true)
            printer.printBitmap(bitmap, callback)
            printer.lineWrap(3, callback)
            printer.cutPaper(callback)
            printer.exitPrinterBufferWithCallback(true, callback)
        } catch (_: Exception) {
            runCatching { printer.exitPrinterBuffer(false) }
            return false
        }
        return withTimeoutOrNull(20_000) { result.await() } == true &&
            service === printer && isReady()
    }

    suspend fun submitDiagnostic(profile: ReceiptPaperProfile = ReceiptPaperProfile.MM58): Boolean {
        val bitmap = renderSlip(profile, "QPass printer check", "TEST 025", "တန်းစီလက်မှတ်", "", null)
        return try { submit(bitmap) } finally { bitmap.recycle() }
    }

    fun renderSlip(profile: ReceiptPaperProfile, branch: String, number: String, serviceName: String, issuedAt: String, waitingAhead: Int?, isReprint: Boolean = false, myanmar: Boolean = false, branchTimezone: String? = null): Bitmap {
        val width = profile.printableWidthDots // Common values; verify the exact printable width on the target firmware.
        val textWidth = width - 32
        val locale = if (myanmar) Locale.forLanguageTag("my") else Locale.ENGLISH
        val printContext = context.createConfigurationContext(Configuration(context.resources.configuration).apply {
            setLocale(locale)
        })
        val myanmarFont = ResourcesCompat.getFont(context, R.font.noto_sans_myanmar)
        val sections = mutableListOf(
            branch to 24f,
            printContext.getString(R.string.slip_title) to 20f,
        )
        if (isReprint) sections += printContext.getString(R.string.slip_reprint) to 18f
        sections += number to (width * 0.26f).coerceAtMost(124f)
        sections += serviceName to 28f
        if (issuedAt.isNotBlank()) {
            sections += printContext.getString(R.string.slip_issued, formatIssuedAt(issuedAt, branchTimezone, locale)) to 18f
        }
        waitingAhead?.let {
            sections += printContext.getString(R.string.slip_waiting_ahead, it) to 18f
        }
        sections += printContext.getString(R.string.slip_instructions) to 20f
        val websiteQr = if (issuedAt.isNotBlank()) {
            context.assets.open("shwe_website_qr.png").use { BitmapFactory.decodeStream(it) }
        } else null
        if (websiteQr != null) sections += printContext.getString(R.string.slip_powered_by) to 16f
        val layouts = sections.map { (text, size) ->
            val paint = TextPaint(Paint.ANTI_ALIAS_FLAG).apply {
                color = Color.BLACK
                textSize = size
                typeface = Typeface.create(myanmarFont ?: Typeface.DEFAULT, if (text == number) Typeface.BOLD else Typeface.NORMAL)
                if (text == number) {
                    val measuredWidth = measureText(text)
                    if (measuredWidth > textWidth) textSize *= textWidth / measuredWidth
                }
            }
            StaticLayout.Builder.obtain(text, 0, text.length, paint, textWidth)
                .setAlignment(Layout.Alignment.ALIGN_CENTER)
                .build()
        }
        val logo = runCatching {
            context.assets.open("shwe_logo.png").use { BitmapFactory.decodeStream(it) }
        }.getOrNull()
        val logoWidth = width * 0.36f
        val logoHeight = logo?.let {
            (logoWidth * it.height / it.width).coerceAtMost(58f)
        } ?: 0f
        val logoSpace = if (logo != null) logoHeight.toInt() + 16 else 0
        val qrSpace = websiteQr?.let { it.height + 8 } ?: 0
        val bitmap = Bitmap.createBitmap(width, 40 + logoSpace + qrSpace + layouts.sumOf { it.height + 14 }, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap).apply { drawColor(Color.WHITE); translate(16f, 20f) }
        if (logo != null) {
            val scaledWidth = logoHeight * logo.width / logo.height
            val left = (textWidth - scaledWidth) / 2f
            val paint = Paint(Paint.FILTER_BITMAP_FLAG).apply {
                colorFilter = ColorMatrixColorFilter(ColorMatrix().apply { setSaturation(0f) })
            }
            try {
                canvas.drawBitmap(logo, null, RectF(left, 0f, left + scaledWidth, logoHeight), paint)
            } finally {
                logo.recycle()
            }
            canvas.translate(0f, logoSpace.toFloat())
        }
        layouts.forEachIndexed { index, layout ->
            if (websiteQr != null && index == layouts.lastIndex) {
                val left = (textWidth - websiteQr.width) / 2
                try {
                    canvas.drawBitmap(websiteQr, left.toFloat(), 0f, null)
                } finally {
                    websiteQr.recycle()
                }
                canvas.translate(0f, qrSpace.toFloat())
            }
            layout.draw(canvas)
            canvas.translate(0f, (layout.height + 14).toFloat())
        }
        return bitmap
    }

    private fun formatIssuedAt(value: String, branchTimezone: String?, locale: Locale): String {
        val normalized = value.replace(Regex("\\.\\d+(?=Z|[+-]\\d{2}:\\d{2}$)"), "")
        val parsed = listOf("yyyy-MM-dd'T'HH:mm:ssXXX", "yyyy-MM-dd'T'HH:mm:ssX")
            .firstNotNullOfOrNull { pattern ->
                runCatching {
                    SimpleDateFormat(pattern, Locale.US).apply { isLenient = false }.parse(normalized)
                }.getOrNull()
            } ?: return value
        return SimpleDateFormat("dd MMM yyyy · h:mm a z", locale)
            .apply { timeZone = TimeZone.getTimeZone(branchTimezone ?: "UTC") }
            .format(parsed as Date)
    }

    fun disconnect() {
        val listener = callback
        callback = null
        service = null
        if (listener != null) runCatching { InnerPrinterManager.getInstance().unBindService(context, listener) }
    }
}
