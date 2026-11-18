import Vapor

struct CreateNote: Content, Validatable {
    let title: String

    static func validations(_ validations: inout Validations) {
        validations.add("title", as: String.self, is: !.empty && .count(...200))
    }
}

struct NoteDTO: Content {
    let id: UUID?
    let title: String
}

struct UserPayload: JWTPayload, Authenticatable {
    let sub: SubjectClaim
    let exp: ExpirationClaim

    func verify(using algorithm: some JWTAlgorithm) async throws {
        try exp.verifyNotExpired()
    }
}
