import Fluent
import Vapor

final class Note: Model, @unchecked Sendable { // SAFETY: Fluent models are confined to one request.
    static let schema = "notes"

    @ID(key: .id) var id: UUID?
    @Field(key: "owner") var owner: String
    @Field(key: "title") var title: String

    init() {}

    init(owner: String, title: String) {
        self.owner = owner
        self.title = title
    }
}
