package com.shwebank.myapplication

import android.content.Context
import androidx.room.Dao
import androidx.room.Database
import androidx.room.Entity
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.Upsert
import kotlinx.serialization.Serializable

@Entity(tableName = "pending_tickets")
@Serializable
internal data class PendingIssue(
    @PrimaryKey val requestId: String,
    val serviceId: String,
    val ticketJson: String? = null,
    val status: String = "REQUEST_PENDING",
    val updatedAt: Long = System.currentTimeMillis(),
)

@Dao
internal interface PendingTicketDao {
    @Query("SELECT * FROM pending_tickets ORDER BY updatedAt DESC LIMIT 1")
    suspend fun latest(): PendingIssue?

    @Upsert
    suspend fun save(item: PendingIssue)

    @Query("DELETE FROM pending_tickets WHERE requestId = :requestId")
    suspend fun delete(requestId: String)
}

@Database(entities = [PendingIssue::class], version = 1, exportSchema = true)
internal abstract class KioskDatabase : RoomDatabase() {
    abstract fun pendingTicketDao(): PendingTicketDao

    companion object {
        fun create(context: Context): KioskDatabase = Room.databaseBuilder(
            context.applicationContext,
            KioskDatabase::class.java,
            "qpass-kiosk.db",
        ).build()
    }
}
