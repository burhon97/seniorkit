import SwiftData
import SwiftUI

@main
struct NotesApp: App {
    var body: some Scene {
        WindowGroup { NotesView(model: NotesModel(service: LiveNotesService())) }
            .modelContainer(for: StoredNote.self)
    }
}
