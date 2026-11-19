import Fluent
import FluentPostgresDriver
import JWT
import Vapor

func configure(_ app: Application) async throws {
    guard let databaseURL = Environment.get("DATABASE_URL"), let secret = Environment.get("JWT_SECRET") else {
        throw Abort(.internalServerError, reason: "DATABASE_URL and JWT_SECRET must be set")
    }
    try app.databases.use(.postgres(url: databaseURL), as: .psql)
    await app.jwt.keys.add(hmac: HMACKey(from: secret), digestAlgorithm: .sha256)
    app.migrations.add(CreateNote())
    app.routes.defaultMaxBodySize = "64kb"
    try app.register(collection: NoteController())
}
