@testable import Notes
import Foundation
import Testing

struct FailingService: NotesService {
    func fetchNotes() async throws -> [Note] { throw URLError(.notConnectedToInternet) }
}

@MainActor
struct NotesModelTests {
    @Test("shows the failed state when the request fails")
    func failure() async {
        let model = NotesModel(service: FailingService())
        await model.load()
        guard case .failed = model.state else { Issue.record("expected failed"); return }
    }
}
