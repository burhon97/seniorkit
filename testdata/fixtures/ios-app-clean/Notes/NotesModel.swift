import Foundation
import Observation
import os
import SwiftData

@Model
final class StoredNote {
    var title: String
    init(title: String) { self.title = title }
}

struct Note: Identifiable, Sendable, Codable {
    let id: UUID
    let title: String
}

protocol NotesService: Sendable {
    func fetchNotes() async throws -> [Note]
}

struct LiveNotesService: NotesService {
    private let logger = Logger(subsystem: "com.example.notes", category: "network")

    func fetchNotes() async throws -> [Note] {
        guard let url = URL(string: "https://api.example.com/notes") else { return [] }
        let (data, response) = try await URLSession.shared.data(from: url)
        guard (response as? HTTPURLResponse)?.statusCode == 200 else {
            logger.error("notes request failed")
            throw URLError(.badServerResponse)
        }
        return try JSONDecoder().decode([Note].self, from: data)
    }
}

@MainActor
@Observable
final class NotesModel {
    enum State { case loading, loaded([Note]), failed }

    private(set) var state: State = .loading
    private let service: any NotesService

    init(service: any NotesService) { self.service = service }

    func load() async {
        do {
            state = .loaded(try await service.fetchNotes())
        } catch {
            state = .failed
        }
    }
}
