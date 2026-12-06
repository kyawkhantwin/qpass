package com.shwebank.myapplication

import android.app.admin.DevicePolicyManager
import android.content.Context
import android.os.Bundle
import android.view.View
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.viewModels
import com.shwebank.myapplication.features.kiosk.presentation.KioskViewModel
import androidx.activity.compose.setContent
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.colorResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.platform.LocalDensity
import com.shwebank.myapplication.features.kiosk.domain.KioskScreen

class MainActivity : ComponentActivity() {
    private val model: KioskViewModel by viewModels()
    private var logoTaps = 0
    private var maintenanceOpen by mutableStateOf(false)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        @Suppress("DEPRECATION")
        window.decorView.systemUiVisibility =
            View.SYSTEM_UI_FLAG_FULLSCREEN or View.SYSTEM_UI_FLAG_HIDE_NAVIGATION or
                View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY or View.SYSTEM_UI_FLAG_LAYOUT_STABLE

        setContent { KioskContent() }
    }

    override fun onResume() {
        super.onResume()
        model.resume()
    }

    @Composable
    private fun KioskContent() = with(model) {
        val font = FontFamily(Font(R.font.noto_sans_myanmar))
        MaterialTheme(
            colorScheme = lightColorScheme(
                primary = colorResource(R.color.kiosk_primary),
                background = colorResource(R.color.kiosk_background),
                onBackground = colorResource(R.color.kiosk_text),
                error = colorResource(R.color.kiosk_error),
            ),
        ) {
            if (maintenanceOpen) MaintenancePrompt()
            Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
                BoxWithConstraints(Modifier.fillMaxSize().imePadding(), contentAlignment = Alignment.TopCenter) {
                    val wide = maxWidth >= 720.dp && LocalDensity.current.fontScale <= 1.3f
                    val ticketSize = if (wide) 104.sp else 72.sp
                    Column(
                        Modifier.widthIn(max = 1080.dp).fillMaxWidth()
                            .verticalScroll(rememberScrollState()).padding(if (wide) 32.dp else 16.dp),
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                    ) {
                        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                            Text(branchName, Modifier.weight(1f).clickable { countLogoTap() }, fontSize = 24.sp, fontFamily = font)
                            TextButton(
                                onClick = { toggleLanguage() },
                                enabled = !isBusy,
                                modifier = Modifier.heightIn(min = 48.dp),
                            ) {
                                Text(getString(if (myanmar) R.string.language_english_label else R.string.language_myanmar_label), fontFamily = font)
                            }
                        }
                        if (isBusy) LinearProgressIndicator(Modifier.fillMaxWidth())
                        if (message.isNotBlank()) Text(message, fontFamily = font,
                            color = if (isBusy) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                            modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                        when (page) {
                            KioskScreen.Activation -> {
                                Text(stringResource(R.string.activate_title), style = MaterialTheme.typography.headlineMedium)
                                ActivationField(apiOrigin, { apiOrigin = it }, R.string.api_origin)
                                ActivationField(deviceId, { deviceId = it }, R.string.device_id)
                                ActivationField(deviceSecret, { deviceSecret = it }, R.string.device_credential, secret = true)
                                ActivationField(maintenancePin, { maintenancePin = it }, R.string.maintenance_pin_set, secret = true)
                                ActivationField(confirmPin, { confirmPin = it }, R.string.maintenance_pin_confirm, secret = true)
                                Button(onClick = { activate() }, enabled = !isBusy, modifier = Modifier.heightIn(min = 56.dp)) {
                                    Text(stringResource(R.string.activate_device))
                                }
                            }
                            KioskScreen.Ticket -> activeTicket?.let { ticket ->
                                val heading = when {
                                    printingSlip -> localized(R.string.ticket_printing, R.string.ticket_printing_my)
                                    printConfirmed -> localized(R.string.ticket_success_heading, R.string.ticket_success_heading_my)
                                    else -> localized(R.string.ticket_saved_heading, R.string.ticket_saved_heading_my)
                                }
                                val detail = when {
                                    printingSlip -> localized(R.string.ticket_print_wait, R.string.ticket_print_wait_my)
                                    printConfirmed -> localized(R.string.ticket_print_submitted, R.string.ticket_print_submitted_my)
                                    else -> localized(R.string.ticket_print_unknown, R.string.ticket_print_unknown_my)
                                }
                                val tone = when {
                                    printingSlip -> MaterialTheme.colorScheme.primary
                                    printConfirmed -> colorResource(R.color.kiosk_success)
                                    else -> MaterialTheme.colorScheme.error
                                }
                                Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally,
                                    verticalArrangement = Arrangement.spacedBy(12.dp)) {
                                    Text(stringResource(heading), color = tone, fontFamily = font, style = MaterialTheme.typography.headlineMedium,
                                        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite }, textAlign = TextAlign.Center)
                                    Text(stringResource(localized(R.string.queue_number_label, R.string.queue_number_label_my)), fontFamily = font)
                                    Text(ticket.number, fontSize = ticketSize, lineHeight = ticketSize, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
                                    Text(if (myanmar) ticket.serviceNameMyanmar ?: ticket.serviceName.orEmpty() else ticket.serviceName.orEmpty(),
                                        fontFamily = font, fontSize = 22.sp, textAlign = TextAlign.Center)
                                    Text(stringResource(detail), fontFamily = font, textAlign = TextAlign.Center)
                                    val canFinish = pendingIssue?.status in setOf("PRINT_CONFIRMED", "PRINT_NOT_AVAILABLE", "PRINT_UNKNOWN")
                                    if (canFinish) Button(onClick = { finishTicket() }, enabled = !isBusy && !finishing,
                                        modifier = Modifier.heightIn(min = 56.dp)) {
                                        Text(stringResource(localized(
                                            if (printConfirmed) R.string.finish else R.string.finish_no_printer,
                                            if (printConfirmed) R.string.finish_my else R.string.finish_no_printer_my,
                                        )), fontFamily = font)
                                    }
                                    if (!printingSlip) OutlinedButton(onClick = { requestMaintenanceAccess() }, modifier = Modifier.heightIn(min = 56.dp)) {
                                        Text(stringResource(localized(R.string.staff_assistance, R.string.staff_assistance_my)), fontFamily = font)
                                    }
                                }
                            }
                            KioskScreen.Services -> {
                                val ready = networkAvailable && backendAvailable
                                Text(stringResource(localized(R.string.service_heading, R.string.service_heading_my)),
                                    fontFamily = font, style = MaterialTheme.typography.headlineMedium)
                                Text(stringResource(localized(R.string.service_subheading, R.string.service_subheading_my)), fontFamily = font)
                                val status = when {
                                    !printerConnected || !printerReady -> localized(R.string.printer_staff_help, R.string.printer_staff_help_my)
                                    ready -> localized(R.string.status_ready, R.string.status_ready_my)
                                    !networkAvailable -> localized(R.string.network_unavailable, R.string.network_unavailable_my)
                                    !backendAvailable -> localized(R.string.service_unavailable, R.string.service_unavailable_my)
                                    else -> localized(R.string.service_unavailable, R.string.service_unavailable_my)
                                }
                                Text(stringResource(status), fontFamily = font,
                                    color = if (ready) colorResource(R.color.kiosk_success) else MaterialTheme.colorScheme.error)
                                if (pendingIssue != null) {
                                    OutlinedButton(onClick = { requestMaintenanceAccess() }, enabled = !isBusy, modifier = Modifier.heightIn(min = 56.dp)) {
                                        Text(stringResource(localized(R.string.staff_recovery, R.string.staff_recovery_my)), fontFamily = font)
                                    }
                                } else {
                                    if (!isBusy && (serviceList.isEmpty() || !backendAvailable)) {
                                        OutlinedButton(onClick = { reloadServices() }, modifier = Modifier.heightIn(min = 56.dp)) {
                                            Text(stringResource(localized(R.string.try_again, R.string.try_again_my)), fontFamily = font)
                                        }
                                    }
                                    val columns = if (wide && serviceList.size <= 8) 2 else 1
                                    serviceList.chunked(columns).forEach { row ->
                                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                            row.forEach { service ->
                                                OutlinedButton(
                                                    onClick = { issueTicket(service) },
                                                    enabled = ready && !isBusy,
                                                modifier = Modifier.weight(1f).heightIn(min = if (wide) 100.dp else 72.dp),
                                                ) {
                                                    val label = if (myanmar) service.myanmarName?.takeIf { it.isNotBlank() } ?: service.name else service.name
                                                    Text(label, fontFamily = font, fontSize = 22.sp, textAlign = TextAlign.Center)
                                                }
                                            }
                                            if (row.size < columns) Spacer(Modifier.weight(1f))
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    @Composable
    private fun ActivationField(value: String, onChange: (String) -> Unit, label: Int, secret: Boolean = false) {
        OutlinedTextField(
            value = value, onValueChange = onChange,
            label = { Text(stringResource(label)) },
            enabled = !model.isBusy, singleLine = true, modifier = Modifier.fillMaxWidth(),
            visualTransformation = if (secret) PasswordVisualTransformation() else VisualTransformation.None,
        )
    }

    override fun onStart() {
        super.onStart()
        // Lock Task starts only after an administrator has allowlisted this package.
        val policy = getSystemService(Context.DEVICE_POLICY_SERVICE) as DevicePolicyManager
        if (policy.isLockTaskPermitted(packageName)) runCatching { startLockTask() }
    }

    override fun onPause() {
        model.pause()
        super.onPause()
    }

    private fun countLogoTap() {
        logoTaps++
        if (logoTaps >= 7) { logoTaps = 0; requestMaintenanceAccess() }
    }

    private fun requestMaintenanceAccess() {
        if (!model.isBusy) maintenanceOpen = true
    }

    @Composable
    private fun MaintenancePrompt() {
        var pin by remember { mutableStateOf("") }
        var rejected by remember { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = { maintenanceOpen = false },
            title = { Text(stringResource(R.string.staff_assistance)) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(pin, { pin = it.filter(Char::isDigit); rejected = false },
                        label = { Text(stringResource(R.string.maintenance_pin_prompt)) },
                        singleLine = true, visualTransformation = PasswordVisualTransformation(),
                        isError = rejected)
                    if (rejected) Text(stringResource(R.string.maintenance_pin_rejected), color = MaterialTheme.colorScheme.error)
                }
            },
            confirmButton = {
                TextButton(enabled = pin.isNotBlank(), onClick = {
                    if (model.verifyMaintenancePin(pin)) {
                        maintenanceOpen = false
                        startActivity(android.content.Intent(this, PrinterDiagnosticActivity::class.java))
                    } else {
                        pin = ""
                        rejected = true
                    }
                }) { Text(stringResource(android.R.string.ok)) }
            },
            dismissButton = {
                TextButton(onClick = { maintenanceOpen = false }) { Text(stringResource(android.R.string.cancel)) }
            },
        )
    }
    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) {
            @Suppress("DEPRECATION")
            window.decorView.systemUiVisibility =
                View.SYSTEM_UI_FLAG_FULLSCREEN or View.SYSTEM_UI_FLAG_HIDE_NAVIGATION or
                    View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY or View.SYSTEM_UI_FLAG_LAYOUT_STABLE
        }
    }
}
