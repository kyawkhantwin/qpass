package com.shwebank.myapplication.features.kiosk.presentation

import android.app.Application
import android.content.res.Configuration
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.shwebank.myapplication.KioskStore
import com.shwebank.myapplication.NetworkMonitor
import com.shwebank.myapplication.PendingIssue
import com.shwebank.myapplication.ProvisionedDevice
import com.shwebank.myapplication.R
import com.shwebank.myapplication.SunmiK2PrinterAdapter
import com.shwebank.myapplication.BuildConfig
import com.shwebank.myapplication.core.network.*
import com.shwebank.myapplication.features.kiosk.domain.KioskScreen
import java.util.UUID
import java.util.Locale
import kotlinx.coroutines.*
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import retrofit2.Response

internal class KioskViewModel(private val app: Application) : AndroidViewModel(app) {
    private val store = KioskStore(app)
    private val printer = SunmiK2PrinterAdapter(app)
    private val networkMonitor = NetworkMonitor(app)

    private var device: ProvisionedDevice? = null
    private var accessToken = ""
    private var branchId = ""
    var branchName by mutableStateOf("Queue Service")
        private set
    var serviceList by mutableStateOf<List<QueueService>>(emptyList())
        private set
    var activeTicket by mutableStateOf<QueueTicket?>(null)
        private set
    var pendingIssue by mutableStateOf<PendingIssue?>(null)
        private set
    var isBusy by mutableStateOf(false)
        private set
    var printerConnected by mutableStateOf(false)
        private set
    var printerReady by mutableStateOf(false)
        private set
    var backendAvailable by mutableStateOf(false)
        private set
    var networkAvailable by mutableStateOf(false)
        private set
    private var serviceRefreshJob: Job? = null
    var myanmar by mutableStateOf(false)
        private set

    var page by mutableStateOf(KioskScreen.Activation)
        private set
    var message by mutableStateOf("")
        private set
    var apiOrigin by mutableStateOf("")
    var deviceId by mutableStateOf("")
    var deviceSecret by mutableStateOf("")
    var maintenancePin by mutableStateOf("")
    var confirmPin by mutableStateOf("")
    var printConfirmed by mutableStateOf(false)
        private set
    var printingSlip by mutableStateOf(false)
        private set
    var finishing by mutableStateOf(false)
        private set

    private fun showActivation() { page = KioskScreen.Activation }
    private fun showServices() { page = KioskScreen.Services }
    private fun showTicket(ticket: QueueTicket, submitted: Boolean, printing: Boolean = false) {
        activeTicket = ticket
        printConfirmed = submitted
        printingSlip = printing
        page = KioskScreen.Ticket
    }

    fun finishTicket() {
        if (finishing || isBusy || pendingIssue?.status !in setOf("PRINT_CONFIRMED", "PRINT_NOT_AVAILABLE", "PRINT_UNKNOWN")) return
        finishing = true
        viewModelScope.launch {
            try {
                store.clearPending()
                pendingIssue = null
                activeTicket = null
                message = ""
                showServices()
            } catch (failure: Exception) {
                message = customerError(failure)
            } finally {
                finishing = false
            }
        }
    }

    fun activate() {
        if (isBusy) return
        val origin = apiOrigin.trim().trimEnd('/')
        val id = deviceId.trim()
        val secret = deviceSecret
        val pin = maintenancePin
        val confirm = confirmPin
        if (origin.isBlank() || id.isBlank() || secret.isBlank()) return activationError(text(R.string.kiosk_activation_required))
        if (pin.length < 6 || pin.any { !it.isDigit() } || pin != confirm) return activationError(text(R.string.kiosk_pin_invalid))
        val candidate = ProvisionedDevice(origin, id, secret, pin)
        setBusy(true, text(R.string.kiosk_activating))
        viewModelScope.launch {
            try {
                val session = withContext(Dispatchers.IO) { authenticate(candidate) }
                if (session.token.isBlank() || session.principal.branchId.isBlank()) error("The server returned an invalid device identity.")
                store.provision(candidate)
                device = candidate
                accessToken = session.token
                branchId = session.principal.branchId
                branchName = session.principal.branchName?.takeIf { it.isNotBlank() } ?: "Queue Service"
                deviceSecret = ""
                maintenancePin = ""
                confirmPin = ""
                showServices()
                loadServices()
            } catch (error: Exception) {
                backendAvailable = false
                setBusy(false, text(R.string.kiosk_activation_failed))
            }
        }
    }

    private suspend fun authenticate(config: ProvisionedDevice): DeviceSession {
        val request = DeviceLogin(config.deviceId, config.secret)
        val response = KioskApi.create(config.apiOrigin).login(request)
        return response.requireData("Device authentication failed. Check activation with an administrator.")
    }

    fun reloadServices() {
        if (isBusy || finishing || activeTicket != null) return
        val config = device ?: return showActivation()
        if (activeTicket == null) {
            showServices()
            setBusy(true, text(R.string.kiosk_connecting))
        }
        viewModelScope.launch {
            try {
                pendingIssue = withContext(Dispatchers.IO) { store.pending() }
                val restored = pendingIssue?.ticketJson?.let { runCatching { Json.decodeFromString<QueueTicket>(it) }.getOrNull() }
                if (restored != null) {
                    activeTicket = restored
                    showTicket(restored, pendingIssue?.status == "PRINT_CONFIRMED")
                } else if (pendingIssue != null) {
                    showServices()
                    message = text(R.string.kiosk_recovery_required)
                }
                if (accessToken.isBlank()) {
                    val session = withContext(Dispatchers.IO) { authenticate(config) }
                    accessToken = session.token
                    branchId = session.principal.branchId
                    branchName = session.principal.branchName?.takeIf { it.isNotBlank() } ?: branchName
                }
                loadServices()
            } catch (error: Exception) {
                backendAvailable = false
                setBusy(false, customerError(error))
            }
        }
    }

    private suspend fun loadServices() {
        val config = device ?: return
        val api = KioskApi.create(config.apiOrigin)
        val all = mutableListOf<QueueService>()
        var page = 1
        var pages = 1
        do {
            var response = withContext(Dispatchers.IO) { api.services("Bearer $accessToken", branchId, page, 100) }
            if (response.code() == 401) {
                val session = withContext(Dispatchers.IO) { authenticate(config) }
                accessToken = session.token
                branchId = session.principal.branchId
                response = withContext(Dispatchers.IO) { api.services("Bearer $accessToken", branchId, page, 100) }
            }
            val envelope = response.requireEnvelope("Could not load services from the server.")
            all += envelope.data.orEmpty().filter { it.active }
            pages = envelope.pagination?.totalPages?.coerceAtLeast(1) ?: 1
            page++
        } while (page <= pages && page <= 100)
        serviceList = all.sortedBy { it.displayOrder }
        pendingIssue = store.pending()
        backendAvailable = true
        setBusy(false, if (serviceList.isEmpty()) text(R.string.kiosk_no_services) else "")
        if (activeTicket == null && pendingIssue != null) {
            message = text(R.string.kiosk_recovery_required)
        }
    }

    fun issueTicket(service: QueueService) {
        if (isBusy || finishing || pendingIssue != null) return
        if (!backendAvailable) return setBusy(false, text(R.string.service_unavailable))
        setBusy(true, app.getString(localized(R.string.ticket_generating, R.string.ticket_generating_my)))
        viewModelScope.launch {
            var savedRequestId: String? = null
            try {
                val config = device ?: error("Device activation required.")
                val requestId = UUID.randomUUID().toString()
                savedRequestId = requestId
                store.saveRequest(requestId, service.id) // Durable idempotency key before HTTP.
                pendingIssue = PendingIssue(requestId, service.id)
                val api = KioskApi.create(config.apiOrigin)
                var response = withContext(Dispatchers.IO) { api.issue("Bearer $accessToken", TicketRequest(service.id, requestId)) }
                if (response.code() == 401) {
                    val session = withContext(Dispatchers.IO) { authenticate(config) }
                    accessToken = session.token
                    response = withContext(Dispatchers.IO) { api.issue("Bearer $accessToken", TicketRequest(service.id, requestId)) }
                }
                val issued = response.requireData("Could not confirm ticket creation. The request is saved for staff recovery.")
                if (issued.requestId != requestId || issued.id.isBlank() || issued.number.isBlank() || issued.originalServiceId != service.id) {
                    error("The server response could not be verified. Ask staff to recover this ticket.")
                }
                if (branchId.isNotBlank() && issued.branchId != branchId) error("Ticket branch verification failed. Ask staff for help.")
                store.saveTicket(issued) // Persist ticket before touching printer hardware.
                pendingIssue = pendingIssue?.copy(ticketJson = kotlinx.serialization.json.Json.encodeToString(issued), status = "GENERATED")
                activeTicket = issued
                printerReady = printerConnected && withContext(Dispatchers.IO) { printer.isReady() }
                if (!printerReady) {
                    store.updateStatus("PRINT_NOT_AVAILABLE")
                    pendingIssue = pendingIssue?.copy(status = "PRINT_NOT_AVAILABLE")
                    showTicket(issued, submitted = false)
                    return@launch
                }
                store.updateStatus("PRINTING")
                pendingIssue = pendingIssue?.copy(status = "PRINTING")
                showTicket(issued, submitted = false, printing = true)
                val bitmap = withContext(Dispatchers.Default) {
                    printer.renderSlip(
                        store.paperProfile(),
                        issued.branchName ?: branchName,
                        issued.number,
                        if (myanmar) issued.serviceNameMyanmar ?: issued.serviceName.orEmpty() else issued.serviceName.orEmpty(),
                        issued.createdAt,
                        issued.waitingAhead,
                        myanmar = myanmar,
                        branchTimezone = issued.branchTimezone,
                        sequenceBatch = issued.sequenceBatch,
                    )
                }
                val accepted = try { withContext(Dispatchers.IO) { printer.submit(bitmap) } } finally { bitmap.recycle() }
                store.updateStatus(if (accepted) "PRINT_CONFIRMED" else "PRINT_UNKNOWN")
                pendingIssue = pendingIssue?.copy(status = if (accepted) "PRINT_CONFIRMED" else "PRINT_UNKNOWN")
                showTicket(issued, accepted)
            } catch (error: Exception) {
                if (savedRequestId != null && activeTicket != null) {
                    runCatching { store.updateStatus("PRINT_UNKNOWN") }
                    pendingIssue = pendingIssue?.copy(status = "PRINT_UNKNOWN")
                }
                val recovered = activeTicket
                if (recovered != null) showTicket(recovered, false)
                else {
                    showServices()
                    setBusy(false, customerError(error))
                }
            } finally {
                isBusy = false
            }
        }
    }

    private fun refreshPrinterState() {
        viewModelScope.launch {
            printerReady = printerConnected && withContext(Dispatchers.IO) { printer.isReady() }
        }
    }

    fun resume() {
        serviceRefreshJob?.cancel()
        serviceRefreshJob = viewModelScope.launch {
            while (isActive) {
                delay(60_000)
                if (activeTicket == null && !isBusy && networkAvailable) reloadServices()
            }
        }
        viewModelScope.launch {
            if (isBusy || finishing) return@launch
            val pending = withContext(Dispatchers.IO) { store.pending() }
            if (isBusy || finishing) return@launch
            pendingIssue = pending
            val recovered = pending?.ticketJson?.let { runCatching { Json.decodeFromString<QueueTicket>(it) }.getOrNull() }
            if (recovered != null) {
                activeTicket = recovered
                showTicket(recovered, pending.status == "PRINT_CONFIRMED")
            } else if (pending == null && activeTicket != null) {
                activeTicket = null
                showServices()
            } else if (pending != null && activeTicket == null) {
                showServices()
                message = text(R.string.kiosk_recovery_required)
            }
        }
    }

    private fun setBusy(busy: Boolean, text: String) {
        isBusy = busy
        message = text
    }
    fun localized(english: Int, myanmarText: Int): Int =
        if (myanmar) myanmarText else english

    private fun activationError(text: String) { message = text }

    private fun text(id: Int): String =
        app.createConfigurationContext(Configuration(app.resources.configuration).apply {
            setLocale(if (myanmar) Locale.forLanguageTag("my") else Locale.ENGLISH)
        }).getString(id)

    private fun customerError(error: Exception): String {
        if (error is CancellationException) throw error
        return text(if (pendingIssue != null) R.string.kiosk_recovery_required else R.string.kiosk_request_failed)
    }


    init {
        myanmar = store.isMyanmar()
        printer.connect { connected ->
            viewModelScope.launch {
                printerConnected = connected
                refreshPrinterState()
            }
        }

        device = store.device()
        networkMonitor.start { available ->
            viewModelScope.launch {
                val newlyAvailable = available && !networkAvailable
                networkAvailable = available
                if (!available) backendAvailable = false
                if (newlyAvailable && device != null && !isBusy) reloadServices()
            }
        }
        if (device == null) showActivation() else {
            showServices()
            reloadServices()
        }
    }

    fun pause() {
        serviceRefreshJob?.cancel()
        serviceRefreshJob = null
    }

    fun toggleLanguage() {
        myanmar = !myanmar
        store.setMyanmar(myanmar)
    }

    fun verifyMaintenancePin(pin: String): Boolean = store.verifyMaintenancePin(pin)

    override fun onCleared() {
        networkMonitor.stop()
        printer.disconnect()
        super.onCleared()
    }
}

private fun <T> Response<Envelope<T>>.requireEnvelope(fallback: String): Envelope<T> {
    val value = body()
    if (!isSuccessful || value == null || !value.success) error(fallback)
    return value
}

private fun <T> Response<Envelope<T>>.requireData(fallback: String): T = requireEnvelope(fallback).data ?: error(fallback)
