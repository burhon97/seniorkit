package com.example

import io.ktor.client.request.get
import io.ktor.http.HttpStatusCode
import io.ktor.server.testing.testApplication
import kotlin.test.Test
import kotlin.test.assertEquals

class NotesTest {
    @Test
    fun `rejects requests without a token`() = testApplication {
        environment { config = io.ktor.server.config.MapApplicationConfig("jwt.secret" to "test", "jwt.issuer" to "i", "jwt.audience" to "a") }
        application { module() }
        assertEquals(HttpStatusCode.Unauthorized, client.get("/api/notes/1").status)
    }
}
