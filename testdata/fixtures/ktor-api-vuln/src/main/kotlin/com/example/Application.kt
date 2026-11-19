package com.example

import io.ktor.server.application.Application
import io.ktor.server.application.install
import io.ktor.server.plugins.cors.routing.CORS
import io.ktor.server.response.respondRedirect
import io.ktor.server.routing.get
import io.ktor.server.routing.routing

fun Application.module() {
    install(CORS) { anyHost() }
    routing {
        get("/go") { call.respondRedirect(call.request.queryParameters["to"] ?: "/") }
    }
}
