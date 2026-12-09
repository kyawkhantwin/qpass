package com.shwebank.myapplication.core.network

import android.util.Log
import com.shwebank.myapplication.BuildConfig
import java.util.concurrent.TimeUnit
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okio.Buffer
import retrofit2.Response
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.Header
import retrofit2.http.POST
import retrofit2.http.Path
import retrofit2.http.Query

private val wireJson = Json { ignoreUnknownKeys = true }

internal interface KioskApi {
    @POST("api/v1/auth/device/login")
    suspend fun login(@Body input: DeviceLogin): Response<Envelope<DeviceSession>>

    @GET("api/v1/kiosk/services")
    suspend fun services(
        @Header("Authorization") authorization: String,
        @Query("branch_id") branchId: String,
        @Query("page") page: Int,
        @Query("page_size") pageSize: Int = 100,
    ): Response<Envelope<List<QueueService>>>

    @POST("api/v1/kiosk/tickets")
    suspend fun issue(@Header("Authorization") authorization: String, @Body input: TicketRequest): Response<Envelope<QueueTicket>>

    @GET("api/v1/kiosk/tickets/{id}")
    suspend fun ticket(@Header("Authorization") authorization: String, @Path("id") id: String): Response<Envelope<QueueTicket>>

    companion object {
        fun create(origin: String): KioskApi {
            val url = origin.toHttpUrl()
            require(url.isHttps && url.username.isEmpty() && url.password.isEmpty() &&
                url.encodedPath == "/" && url.query == null && url.fragment == null) {
                "Enter the HTTPS origin of the Go API."
            }
            val clientBuilder = OkHttpClient.Builder()
                .connectTimeout(5, TimeUnit.SECONDS)
                .readTimeout(15, TimeUnit.SECONDS)
                .writeTimeout(10, TimeUnit.SECONDS)
                .callTimeout(25, TimeUnit.SECONDS)
                .followRedirects(false)
                .retryOnConnectionFailure(false)
            if (BuildConfig.DEBUG) {
                clientBuilder.addInterceptor(Interceptor { chain: Interceptor.Chain ->
                    val request = chain.request()
                    val requestBody = request.body?.let { body ->
                        val buffer = Buffer()
                        body.writeTo(buffer)
                        buffer.readUtf8()
                    }.orEmpty()
                    Log.d("QPassHttp", "${request.method} ${request.url}\n$requestBody")
                    val response = chain.proceed(request)
                    Log.d("QPassHttp", "${response.code} ${response.peekBody(1_048_576).string()}")
                    response
                })
            }
            val client = clientBuilder.build()
            return Retrofit.Builder()
                .baseUrl(url)
                .client(client)
                .addConverterFactory(wireJson.asConverterFactory("application/json".toMediaType()))
                .build()
                .create(KioskApi::class.java)
        }
    }
}

@Serializable
internal data class Envelope<T>(
    val success: Boolean,
    val data: T? = null,
    val pagination: Pagination? = null,
    @SerialName("request_id") val requestId: String? = null,
)

@Serializable
internal data class Pagination(@SerialName("total_pages") val totalPages: Int)

@Serializable
internal data class DeviceLogin(@SerialName("device_id") val id: String, val secret: String)

@Serializable
internal data class DeviceSession(
    @SerialName("access_token") val token: String,
    @SerialName("token_type") val tokenType: String,
    val principal: DevicePrincipal,
)

@Serializable
internal data class DevicePrincipal(
    val id: String,
    @SerialName("actor_type") val actorType: String,
    @SerialName("device_type") val deviceType: String,
    @SerialName("branch_id") val branchId: String,
    @SerialName("branch_name") val branchName: String? = null,
)

@Serializable
internal data class QueueService(
    val id: String,
    val name: String,
    @SerialName("name_mm") val myanmarName: String? = null,
    @SerialName("display_order") val displayOrder: Int,
    @SerialName("is_active") val active: Boolean,
)

@Serializable
internal data class TicketRequest(
    @SerialName("service_id") val serviceId: String,
    @SerialName("request_id") val requestId: String,
)

@Serializable
internal data class QueueTicket(
    val id: String,
    @SerialName("branch_id") val branchId: String,
    @SerialName("original_service_id") val originalServiceId: String,
    @SerialName("request_id") val requestId: String,
    @SerialName("creator_subject") val creatorId: String,
    @SerialName("ticket_number") val number: String,
    @SerialName("sequence_batch") val sequenceBatch: Int = 1,
    @SerialName("branch_name") val branchName: String? = null,
    @SerialName("service_name") val serviceName: String? = null,
    @SerialName("service_name_mm") val serviceNameMyanmar: String? = null,
    @SerialName("business_date") val businessDate: String,
    @SerialName("branch_timezone") val branchTimezone: String? = null,
    @SerialName("created_at") val createdAt: String,
    @SerialName("waiting_ahead") val waitingAhead: Int? = null,
    val status: String,
)
