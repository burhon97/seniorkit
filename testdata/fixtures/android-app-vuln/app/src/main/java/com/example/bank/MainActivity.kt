package com.example.bank

import android.app.Activity
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.database.sqlite.SQLiteDatabase
import android.os.Bundle
import android.util.Log
import android.webkit.WebView

class MainActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val web = WebView(this)
        web.settings.javaScriptEnabled = true
        web.settings.allowFileAccess = true
        web.addJavascriptInterface(Bridge(), "bank")
        val prefs = getSharedPreferences("auth", Context.MODE_WORLD_READABLE)
        val token = intent.getStringExtra("token")
        prefs.edit().putString("auth_token", token).apply()
        Log.d("Bank", "token=$token")
        val pi = PendingIntent.getActivity(this, 1, Intent(this, MainActivity::class.java), 0)
    }

    fun find(db: SQLiteDatabase, name: String) = db.rawQuery("select * from accounts where name = '$name'", null)
}

class Bridge
