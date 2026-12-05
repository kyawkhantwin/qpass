package com.shwebank.myapplication

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities

/** Reports a validated internet route; backend reachability is checked separately by the API. */
internal class NetworkMonitor(context: Context) {
    private val manager = context.applicationContext
        .getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
    private var callback: ConnectivityManager.NetworkCallback? = null

    fun start(onChanged: (Boolean) -> Unit) {
        if (callback != null) return
        val listener = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) = onChanged(hasValidatedInternet())
            override fun onLost(network: Network) = onChanged(hasValidatedInternet())
            override fun onCapabilitiesChanged(network: Network, capabilities: NetworkCapabilities) {
                onChanged(hasValidatedInternet())
            }
        }
        callback = listener
        try {
            manager.registerDefaultNetworkCallback(listener)
            onChanged(hasValidatedInternet())
        } catch (_: RuntimeException) {
            callback = null
            onChanged(false)
        }
    }

    fun stop() {
        callback?.let { runCatching { manager.unregisterNetworkCallback(it) } }
        callback = null
    }

    private fun hasValidatedInternet(): Boolean {
        val network = manager.activeNetwork ?: return false
        val capabilities = manager.getNetworkCapabilities(network) ?: return false
        return capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
    }
}
