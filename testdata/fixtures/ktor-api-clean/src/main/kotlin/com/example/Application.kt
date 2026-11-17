package com.example

import io.ktor.http.HttpStatusCode
import io.ktor.serialization.kotlinx.json.json
import io.ktor.server.application.Application
import io.ktor.server.application.install
import io.ktor.server.auth.authenticate
import io.ktor.server.plugins.contentnegotiation.ContentNegotiation
import io.ktor.server.plugins.statuspages.StatusPages
import io.ktor.server.response.respond
import io.ktor.server.routing.routing

class NoteNotFound : RuntimeException("note not found")

fun Application.module() {
    install(ContentNegotiation) { json() }
    install(StatusPages) {
        exception<NoteNotFound> { call, _ -> call.respond(HttpStatusCode.NotFound, mapOf("error" to "not found")) }
        exception<Throwable> { call, cause ->
            call.application.log.error("unhandled", cause)
            call.respond(HttpStatusCode.InternalServerError, mapOf("error" to "internal error"))
        }
    }
    configureAuth()
    routing {
        authenticate("auth-jwt") { noteRoutes(NoteService()) }
    }
}
