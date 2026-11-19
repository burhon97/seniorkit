import Fluent
import JWT
import Vapor

struct NoteController: RouteCollection {
    func boot(routes: any RoutesBuilder) throws {
        let notes = routes.grouped("notes").grouped(UserPayload.authenticator(), UserPayload.guardMiddleware())
        notes.post(use: create)
        notes.get(":id", use: show)
    }

    @Sendable
    func create(req: Request) async throws -> NoteDTO {
        let user = try req.auth.require(UserPayload.self)
        try CreateNote.validate(content: req)
        let input = try req.content.decode(CreateNote.self)
        let note = Note(owner: user.sub.value, title: input.title)
        try await note.save(on: req.db)
        return NoteDTO(id: note.id, title: note.title)
    }

    @Sendable
    func show(req: Request) async throws -> NoteDTO {
        let user = try req.auth.require(UserPayload.self)
        guard let id = req.parameters.get("id", as: UUID.self),
              let note = try await Note.query(on: req.db).filter(\.$id == id).filter(\.$owner == user.sub.value).first()
        else { throw Abort(.notFound) }
        return NoteDTO(id: note.id, title: note.title)
    }
}
