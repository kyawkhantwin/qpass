package com.shwebank.myapplication.features.maintenance.presentation

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.shwebank.myapplication.*
import com.shwebank.myapplication.core.network.KioskApi
import com.shwebank.myapplication.core.network.QueueTicket
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.json.Json

internal class PrinterMaintenanceViewModel(application: Application) : AndroidViewModel(application) {
    private val store = KioskStore(application)
    private val printer = SunmiK2PrinterAdapter(application)

    var printing by mutableStateOf(false)
        private set
    var hasPendingOperation by mutableStateOf(false)
        private set
    var connected by mutableStateOf(false)
        private set
    var status by mutableIntStateOf(R.string.printer_connecting)
        private set
    var profile by mutableStateOf(ReceiptPaperProfile.MM58)
        private set

    init {
        profile = store.paperProfile()
        printer.connect { available ->
            viewModelScope.launch {
                connected = available
                if (!printing) status = if (available) R.string.printer_ready else R.string.printer_disconnected
            }
        }
        viewModelScope.launch { hasPendingOperation = store.pending() != null }
    }

    fun changeProfile(option: ReceiptPaperProfile) {
        if (printing) return
        store.setPaperProfile(option)
        profile = option
    }

    fun printDiagnostic() {
        if (printing || !connected) return
        printing = true
        status = R.string.printer_submitting
        viewModelScope.launch {
            try {
                val confirmed = withContext(Dispatchers.IO) { printer.submitDiagnostic(profile) }
                status = if (confirmed) R.string.printer_submitted else R.string.printer_unknown
            } finally {
                printing = false
            }
        }
    }
    fun reprintOrRecover() {
        if (printing || !connected || !hasPendingOperation) return
        printing = true
        status = R.string.printer_submitting
        viewModelScope.launch {
            try {
                val operation = store.pending() ?: error("No pending ticket needs recovery.")
                val config = store.device() ?: error("Reactivation is required before ticket recovery.")
                val existing = operation.ticketJson?.let { Json.decodeFromString<QueueTicket>(it) }
                val ticket = if (existing != null) existing else withContext(Dispatchers.IO) {
                    val api = KioskApi.create(config.apiOrigin)
                    val session = api.login(com.shwebank.myapplication.core.network.DeviceLogin(config.deviceId, config.secret))
                        .body()?.data ?: error("Device authentication failed during recovery.")
                    val result = api.issue("Bearer ${session.token}", com.shwebank.myapplication.core.network.TicketRequest(operation.serviceId, operation.requestId))
                    val envelope = result.body()
                    if (!result.isSuccessful || envelope?.success != true) error("Could not recover the original ticket request.")
                    envelope.data ?: error("The server returned no ticket for the saved request.")
                }
                if (ticket.requestId != operation.requestId || ticket.originalServiceId != operation.serviceId || ticket.id.isBlank() || ticket.number.isBlank()) {
                    error("The recovered response does not match the saved ticket request.")
                }
                if (existing == null) store.saveTicket(ticket)
                store.updateStatus("PRINTING")
                val bitmap = withContext(Dispatchers.Default) {
                    printer.renderSlip(store.paperProfile(), ticket.branchName ?: "Queue Service", ticket.number,
                        if (store.isMyanmar()) ticket.serviceNameMyanmar ?: ticket.serviceName.orEmpty() else ticket.serviceName.orEmpty(),
                        ticket.createdAt, ticket.waitingAhead, isReprint = existing != null,
                        myanmar = store.isMyanmar(), branchTimezone = ticket.branchTimezone, sequenceBatch = ticket.sequenceBatch)
                }
                val submitted = try { withContext(Dispatchers.IO) { printer.submit(bitmap) } } finally { bitmap.recycle() }
                store.updateStatus(if (submitted) "PRINT_CONFIRMED" else "PRINT_UNKNOWN")
                status = if (submitted) R.string.printer_submitted else R.string.printer_unknown
            } catch (_: Exception) {
                store.updateStatus("PRINT_UNKNOWN")
                status = R.string.printer_unknown
            } finally {
                printing = false
                hasPendingOperation = store.pending() != null
            }
        }
    }

    override fun onCleared() {
        printer.disconnect()
        super.onCleared()
    }
}
