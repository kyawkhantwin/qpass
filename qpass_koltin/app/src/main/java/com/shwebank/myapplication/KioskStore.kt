package com.shwebank.myapplication

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.nio.ByteBuffer
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import kotlinx.serialization.encodeToString

internal data class ProvisionedDevice(val apiOrigin: String, val deviceId: String, val secret: String, val maintenancePin: String)

/** Stores provisioned credentials encrypted with an Android Keystore AES-GCM key. */
internal class KioskStore(context: Context) {
    private val prefs = context.getSharedPreferences("qpass-kiosk", Context.MODE_PRIVATE)
    private val pendingDao = KioskDatabase.create(context).pendingTicketDao()

    fun provision(config: ProvisionedDevice) {
        val payload = listOf(config.apiOrigin, config.deviceId, config.secret, config.maintenancePin).joinToString("\n")
        check(prefs.edit().putString(DEVICE_KEY, encrypt(payload)).commit()) { "Unable to save activation." }
    }

    fun device(): ProvisionedDevice? = runCatching {
        val encoded = prefs.getString(DEVICE_KEY, null) ?: return null
        val parts = decrypt(encoded).split("\n")
        if (parts.size != 4) return null
        ProvisionedDevice(parts[0], parts[1], parts[2], parts[3])
    }.getOrNull()

    @Synchronized
    fun verifyMaintenancePin(candidate: String, now: Long = System.currentTimeMillis()): Boolean {
        val blockedUntil = prefs.getLong(PIN_BLOCKED_UNTIL, 0L)
        if (now < blockedUntil) return false
        val expected = device()?.maintenancePin ?: return false
        if (candidate == expected) {
            prefs.edit().remove(PIN_FAILURES).remove(PIN_BLOCKED_UNTIL).commit()
            return true
        }
        val failures = prefs.getInt(PIN_FAILURES, 0) + 1
        val editor = prefs.edit().putInt(PIN_FAILURES, failures)
        if (failures >= 5) editor.putLong(PIN_BLOCKED_UNTIL, now + 5 * 60 * 1000L).putInt(PIN_FAILURES, 0)
        editor.commit()
        return false
    }

    fun paperProfile(): ReceiptPaperProfile = if (prefs.getInt(PAPER_WIDTH_MM, 58) == 80) ReceiptPaperProfile.MM80 else ReceiptPaperProfile.MM58

    fun setPaperProfile(profile: ReceiptPaperProfile) {
        check(prefs.edit().putInt(PAPER_WIDTH_MM, profile.widthMm).commit()) { "Could not save the printer paper profile." }
    }

    fun isMyanmar(): Boolean = prefs.getBoolean(MYANMAR_LANGUAGE, false)

    fun setMyanmar(enabled: Boolean) {
        check(prefs.edit().putBoolean(MYANMAR_LANGUAGE, enabled).commit()) { "Could not save the language preference." }
    }

    suspend fun saveRequest(requestId: String, serviceId: String) {
        pendingDao.save(PendingIssue(requestId, serviceId))
    }

    suspend fun saveTicket(ticket: com.shwebank.myapplication.core.network.QueueTicket) {
        val current = pending() ?: error("Ticket request is missing from recovery storage.")
        pendingDao.save(current.copy(ticketJson = kotlinx.serialization.json.Json.encodeToString(ticket), status = "GENERATED", updatedAt = System.currentTimeMillis()))
    }

    suspend fun updateStatus(status: String) {
        pending()?.let { pendingDao.save(it.copy(status = status, updatedAt = System.currentTimeMillis())) }
    }

    suspend fun pending(): PendingIssue? = pendingDao.latest()

    suspend fun clearPending() { pending()?.let { pendingDao.delete(it.requestId) } }

    private fun encrypt(value: String): String {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, key())
        val data = cipher.doFinal(value.toByteArray(Charsets.UTF_8))
        val packet = ByteBuffer.allocate(4 + cipher.iv.size + data.size).putInt(cipher.iv.size).put(cipher.iv).put(data).array()
        return Base64.encodeToString(packet, Base64.NO_WRAP)
    }

    private fun decrypt(encoded: String): String {
        val packet = ByteBuffer.wrap(Base64.decode(encoded, Base64.NO_WRAP))
        val ivSize = packet.int
        require(ivSize in 12..16)
        val iv = ByteArray(ivSize).also(packet::get)
        val encrypted = ByteArray(packet.remaining()).also(packet::get)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, iv))
        return String(cipher.doFinal(encrypted), Charsets.UTF_8)
    }

    private fun key(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setRandomizedEncryptionRequired(true)
                .build())
            generateKey()
        }
    }

    private companion object {
        const val ALIAS = "qpass-kiosk-device-v1"
        const val DEVICE_KEY = "device_credentials_ciphertext"
        const val PIN_FAILURES = "maintenance_pin_failures"
        const val PIN_BLOCKED_UNTIL = "maintenance_pin_blocked_until"
        const val PAPER_WIDTH_MM = "printer_paper_width_mm"
        const val MYANMAR_LANGUAGE = "myanmar_language"
    }
}
