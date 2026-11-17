package com.example

import io.ktor.http.HttpStatusCode
import io.ktor.server.auth.jwt.JWTPrincipal
import io.ktor.server.auth.principal
import io.ktor.server.request.receive
import io.ktor.server.response.respond
import io.ktor.server.routing.Route
import io.ktor.server.routing.get
import io.ktor.server.routing.post
import io.ktor.server.routing.route
import kotlinx.serialization.Serializable
import java.util.concurrent.ConcurrentHashMap

@Serializable data class CreateNoteRequest(val title: String)

@Serializable data class NoteResponse(val id: Long, val title: String)

class NoteService {
    private val notes = ConcurrentHashMap<Long, Pair<String, String>>()

    fun create(owner: String, title: String): NoteResponse {
        val id = (notes.keys.maxOrNull() ?: 0) + 1
        notes[id] = owner to title
        return NoteResponse(id, title)
    }

    fun get(owner: String, id: Long): NoteResponse {
        val (noteOwner, title) = notes[id] ?: throw NoteNotFound()
        if (noteOwner != owner) throw NoteNotFound()
        return NoteResponse(id, title)
    }
}

fun Route.noteRoutes(service: NoteService) {
    route("/api/notes") {
        post {
            val req = call.receive<CreateNoteRequest>()
            if (req.title.isBlank() || req.title.length > 200) return@post call.respond(HttpStatusCode.BadRequest, mapOf("error" to "invalid title"))
            val owner = call.principal<JWTPrincipal>()?.subject ?: return@post call.respond(HttpStatusCode.Unauthorized)
            call.respond(HttpStatusCode.Created, service.create(owner, req.title))
        }
        get("/{id}") {
            val id = call.parameters["id"]?.toLongOrNull() ?: return@get call.respond(HttpStatusCode.BadRequest, mapOf("error" to "invalid id"))
            val owner = call.principal<JWTPrincipal>()?.subject ?: return@get call.respond(HttpStatusCode.Unauthorized)
            call.respond(service.get(owner, id))
        }
    }
}
