package com.shwebank.myapplication

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.viewModels
import com.shwebank.myapplication.features.maintenance.presentation.PrinterMaintenanceViewModel
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp

/** Internal maintenance activity. MainActivity gates entry with the provisioned staff PIN. */
class PrinterDiagnosticActivity : ComponentActivity() {
    private val model: PrinterMaintenanceViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent { with(model) {
            MaterialTheme {
                Surface(Modifier.fillMaxSize()) {
                    Column(
                        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(24.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Text(stringResource(R.string.staff_assistance), style = MaterialTheme.typography.headlineMedium)
                        Text(stringResource(status))
                        if (printing) LinearProgressIndicator(Modifier.fillMaxWidth())
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            ReceiptPaperProfile.entries.forEach { option ->
                                FilterChip(
                                    selected = profile == option,
                                    enabled = !printing,
                                    onClick = { changeProfile(option) },
                                    label = { Text(stringResource(R.string.printer_paper_width, option.widthMm)) },
                                )
                            }
                        }
                        Button(onClick = { printDiagnostic() }, enabled = connected && !printing) {
                            Text(stringResource(R.string.printer_test_slip))
                        }
                        OutlinedButton(onClick = { reprintOrRecover() }, enabled = connected && !printing && hasPendingOperation) {
                            Text(stringResource(R.string.printer_reprint_ticket))
                        }
                        TextButton(onClick = { finish() }, enabled = !printing) { Text(stringResource(android.R.string.cancel)) }
                    }
                }
            }
        }
        }
    }
}
