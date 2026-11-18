import SwiftUI

struct NotesView: View {
    let model: NotesModel

    var body: some View {
        NavigationStack {
            Group {
                switch model.state {
                case .loading: ProgressView()
                case .failed: ContentUnavailableView("Could not load notes", systemImage: "wifi.exclamationmark")
                case let .loaded(notes):
                    List(notes) { note in Text(note.title) }
                }
            }
            .navigationTitle("Notes")
        }
        .task { await model.load() }
    }
}
