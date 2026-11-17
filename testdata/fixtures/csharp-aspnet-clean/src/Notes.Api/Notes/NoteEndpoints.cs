using System.Security.Claims;
using Microsoft.AspNetCore.Http.HttpResults;

namespace Notes.Api.Notes;

/// <summary>The /notes routes. Every route requires a signed-in user and works on that user's notes only.</summary>
public static class NoteEndpoints
{
    public static IEndpointRouteBuilder MapNoteEndpoints(this IEndpointRouteBuilder app)
    {
        var notes = app.MapGroup("/notes").RequireAuthorization();
        notes.MapGet("/", ListAsync);
        notes.MapGet("/{id:guid}", GetAsync).WithName("GetNote");
        notes.MapPost("/", CreateAsync);
        notes.MapDelete("/{id:guid}", DeleteAsync);
        return app;
    }

    private static string Owner(ClaimsPrincipal user) =>
        user.FindFirstValue(ClaimTypes.NameIdentifier) ?? throw new InvalidOperationException("Authenticated user has no subject.");

    private static async Task<Ok<IReadOnlyList<NoteResponse>>> ListAsync(
        ClaimsPrincipal user, NoteService service, CancellationToken ct, int page = 1, int pageSize = 20) =>
        TypedResults.Ok(await service.ListAsync(Owner(user), page, pageSize, ct));

    private static async Task<Ok<NoteResponse>> GetAsync(Guid id, ClaimsPrincipal user, NoteService service, CancellationToken ct) =>
        TypedResults.Ok(await service.GetAsync(Owner(user), id, ct));

    private static async Task<CreatedAtRoute<NoteResponse>> CreateAsync(
        NoteRequest request, ClaimsPrincipal user, NoteService service, CancellationToken ct)
    {
        var note = await service.CreateAsync(Owner(user), request, ct);
        return TypedResults.CreatedAtRoute(note, "GetNote", new { id = note.Id });
    }

    private static async Task<NoContent> DeleteAsync(Guid id, ClaimsPrincipal user, NoteService service, CancellationToken ct)
    {
        await service.DeleteAsync(Owner(user), id, ct);
        return TypedResults.NoContent();
    }
}
