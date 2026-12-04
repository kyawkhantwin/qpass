package com.shwebank.myapplication

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.lifecycle.lifecycleScope
import com.shwebank.myapplication.databinding.ActivityPrinterDiagnosticBinding
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

class PrinterDiagnosticActivity : ComponentActivity() {
    private lateinit var binding: ActivityPrinterDiagnosticBinding
    private lateinit var printer: SunmiK2PrinterAdapter
    private var printing = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityPrinterDiagnosticBinding.inflate(layoutInflater)
        setContentView(binding.root)
        printer = SunmiK2PrinterAdapter(applicationContext)
        binding.printTest.setOnClickListener {
            if (printing) return@setOnClickListener
            printing = true
            binding.printTest.isEnabled = false
            binding.printerStatus.setText(R.string.printer_submitting)
            lifecycleScope.launch {
                val submitted = withContext(Dispatchers.IO) { printer.submitDiagnostic() }
                binding.printerStatus.setText(if (submitted) R.string.printer_submitted else R.string.printer_unknown)
                printing = false
                binding.printTest.isEnabled = submitted && printer.connected
            }
        }
        binding.printerStatus.setText(R.string.printer_connecting)
        printer.connect { connected ->
            runOnUiThread {
                if (isDestroyed || printing) return@runOnUiThread
                binding.printTest.isEnabled = connected
                binding.printerStatus.setText(if (connected) R.string.printer_ready else R.string.printer_disconnected)
            }
        }
    }

    override fun onDestroy() {
        printer.disconnect()
        super.onDestroy()
    }
}
