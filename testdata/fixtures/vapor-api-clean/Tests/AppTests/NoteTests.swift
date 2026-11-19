@testable import App
import Testing
import VaporTesting

@Suite("Notes")
struct NoteTests {
    @Test("rejects requests without a token")
    func requiresAuth() async throws {
        try await withApp(configure: { app in try app.register(collection: NoteController()) }) { app in
            try await app.testing().test(.POST, "notes", afterResponse: { res async in
                #expect(res.status == .unauthorized)
            })
        }
    }
}
